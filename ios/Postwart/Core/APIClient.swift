import Foundation

struct APIError: LocalizedError {
    let status: Int
    let message: String
    var errorDescription: String? { message }
}

/// Spricht die API von stalwart-dash an. Läuft die Sitzung ab, meldet sich der
/// Client mit den Zugangsdaten aus dem Schlüsselbund selbst neu an.
final class APIClient: @unchecked Sendable {
    private let lock = NSLock()
    private var _credentials: Credentials?
    private var _token: String?
    var onLoggedOut: (@MainActor () -> Void)?

    private let session: URLSession = {
        let cfg = URLSessionConfiguration.default
        cfg.timeoutIntervalForRequest = 30
        cfg.httpCookieStorage = nil
        cfg.httpShouldSetCookies = false
        return URLSession(configuration: cfg)
    }()

    var credentials: Credentials? {
        get { lock.withLock { _credentials } }
        set { lock.withLock { _credentials = newValue } }
    }
    private var token: String? {
        get { lock.withLock { _token } }
        set { lock.withLock { _token = newValue } }
    }

    static let decoder: JSONDecoder = {
        let d = JSONDecoder()
        d.dateDecodingStrategy = .custom { dec in
            let s = try dec.singleValueContainer().decode(String.self)
            let f = ISO8601DateFormatter()
            f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
            if let date = f.date(from: s) { return date }
            f.formatOptions = [.withInternetDateTime]
            return f.date(from: s) ?? Date(timeIntervalSince1970: 0)
        }
        return d
    }()

    // MARK: Anmeldung

    struct LoginResponse: Decodable {
        let token: String
        let user: String
        let edition: String?
    }

    @discardableResult
    func login(_ c: Credentials) async throws -> LoginResponse {
        var body: [String: String] = [:]
        if !c.apiKey.isEmpty { body["apiKey"] = c.apiKey } else { body = ["username": c.username, "password": c.password] }
        let data = try await raw("POST", "/api/v1/auth/login", server: c.server, json: try JSONEncoder().encode(body), auth: false)
        let res = try Self.decoder.decode(LoginResponse.self, from: data)
        credentials = c
        token = res.token
        return res
    }

    func logout() async {
        if credentials != nil { _ = try? await raw("POST", "/api/v1/auth/logout", json: nil, auth: true) }
        token = nil
        credentials = nil
    }

    // MARK: Anfragen

    func get<T: Decodable>(_ path: String, query: [String: String] = [:]) async throws -> T {
        try await send("GET", path, query: query, json: nil)
    }

    func post<T: Decodable>(_ path: String, body: some Encodable) async throws -> T {
        try await send("POST", path, query: [:], json: try JSONEncoder().encode(body))
    }

    func put<T: Decodable>(_ path: String, body: some Encodable) async throws -> T {
        try await send("PUT", path, query: [:], json: try JSONEncoder().encode(body))
    }

    private func send<T: Decodable>(_ method: String, _ path: String, query: [String: String], json: Data?) async throws -> T {
        var full = path
        if !query.isEmpty {
            var comps = URLComponents()
            comps.queryItems = query.filter { !$0.value.isEmpty }.sorted { $0.key < $1.key }.map { URLQueryItem(name: $0.key, value: $0.value) }
            full += "?" + (comps.percentEncodedQuery ?? "")
        }
        let data: Data
        do {
            if token == nil, let c = credentials { try await login(c) }
            data = try await raw(method, full, json: json, auth: true)
        } catch let e as APIError where e.status == 401 {
            // Sitzung abgelaufen (z. B. Neustart des Containers): einmal neu anmelden.
            guard let c = credentials, path != "/api/v1/auth/login" else { throw e }
            do {
                try await login(c)
            } catch {
                if let cb = onLoggedOut { await cb() }
                throw error
            }
            data = try await raw(method, full, json: json, auth: true)
        }
        do {
            return try Self.decoder.decode(T.self, from: data)
        } catch {
            throw APIError(status: 0, message: "Antwort nicht lesbar: \(error.localizedDescription)")
        }
    }

    private func raw(_ method: String, _ path: String, server: String? = nil, json: Data?, auth: Bool) async throws -> Data {
        guard let base = server ?? credentials?.server,
              let url = URL(string: base.trimmingCharacters(in: CharacterSet(charactersIn: "/")) + path) else {
            throw APIError(status: 0, message: "Ungültige Server-Adresse")
        }
        var req = URLRequest(url: url)
        req.httpMethod = method
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        if let json {
            req.httpBody = json
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        }
        if auth, let token { req.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization") }
        let (data, resp): (Data, URLResponse)
        do {
            (data, resp) = try await session.data(for: req)
        } catch {
            throw APIError(status: 0, message: "Server nicht erreichbar: \(error.localizedDescription)")
        }
        let status = (resp as? HTTPURLResponse)?.statusCode ?? 0
        guard (200..<300).contains(status) else {
            let msg = (try? JSONDecoder().decode([String: String].self, from: data))?["error"] ?? "HTTP \(status)"
            throw APIError(status: status, message: msg)
        }
        return data
    }

    // MARK: JMAP (Verwaltung)

    struct JMAPEnvelope: Decodable { let methodResponses: [JSONValue] }

    struct JMAPRequest: Encodable { let methodCalls: [JSONValue] }

    func jmap(_ calls: [(String, JSONValue, String)]) async throws -> [(name: String, args: JSONValue, id: String)] {
        let body = JMAPRequest(methodCalls: calls.map { .array([.string($0.0), $0.1, .string($0.2)]) })
        let env: JMAPEnvelope = try await post("/api/v1/jmap", body: body)
        let out = env.methodResponses.compactMap { r -> (String, JSONValue, String)? in
            guard case .array(let a) = r, a.count == 3, let n = a[0].string, let id = a[2].string else { return nil }
            return (n, a[1], id)
        }
        if let err = out.first(where: { $0.0 == "error" }) {
            throw APIError(status: 0, message: "Stalwart: " + describe(err.1))
        }
        return out.map { (name: $0.0, args: $0.1, id: $0.2) }
    }

    func list(_ obj: String, filter: JSONValue? = nil) async throws -> [JSONValue] {
        var q: [String: JSONValue] = ["limit": 1000]
        if let filter { q["filter"] = filter }
        let ref: JSONValue = .object(["resultOf": "q", "name": .string("x:\(obj)/query"), "path": "/ids"])
        let res = try await jmap([("x:\(obj)/query", .object(q), "q"), ("x:\(obj)/get", .object(["#ids": ref]), "g")])
        return res.first { $0.name == "x:\(obj)/get" }?.args["list"]?.listValues ?? []
    }

    func get(_ obj: String, ids: [String]?) async throws -> [JSONValue] {
        let idv: JSONValue = ids.map { .array($0.map { .string($0) }) } ?? .null
        let res = try await jmap([("x:\(obj)/get", .object(["ids": idv]), "g")])
        return res.first?.args["list"]?.listValues ?? []
    }

    @discardableResult
    func set(_ obj: String, create: JSONValue? = nil, update: [String: JSONValue]? = nil, destroy: [String]? = nil) async throws -> JSONValue {
        var args: [String: JSONValue] = [:]
        if let create { args["create"] = .object(["n1": create]) }
        if let update { args["update"] = .object(update) }
        if let destroy { args["destroy"] = .array(destroy.map { .string($0) }) }
        let res = try await jmap([("x:\(obj)/set", .object(args), "s")])
        let r = res.first?.args ?? .null
        for key in ["notCreated", "notUpdated", "notDestroyed"] {
            if let first = r[key]?.object?.values.first {
                throw APIError(status: 0, message: "Stalwart hat abgelehnt: " + describe(first))
            }
        }
        return r
    }

    func action(_ type: String) async throws {
        try await set("Action", create: .variant(type))
    }

    private func describe(_ e: JSONValue) -> String {
        var parts = [e["type"]?.string, e["description"]?.string].compactMap { $0 }
        if let props = e["properties"]?.listValues.compactMap(\.string), !props.isEmpty {
            parts.append("(Felder: \(props.joined(separator: ", ")))")
        }
        return parts.isEmpty ? "Unbekannter Fehler" : parts.joined(separator: " – ")
    }
}
