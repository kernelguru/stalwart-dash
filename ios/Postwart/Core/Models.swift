import Foundation

// MARK: Übersicht

struct Card: Decodable, Identifiable, Hashable {
    let key: String
    let label: String
    let value: Double
    let previous: Double?
    let unit: String?
    let present: Bool
    var id: String { key }

    var trend: Double? {
        guard let p = previous else { return nil }
        if p == 0 { return value == 0 ? 0 : nil }
        return (value - p) / p * 100
    }
}

struct Overview: Decodable {
    let scrapeUp: Bool?
    let traffic: [Card]
    let live: [Card]
    let security: [Card]
    let mailAuth: [Card]
    let rejectReasons: [Card]
    let errors: [String]?
}

struct SeriesPoint: Decodable, Hashable {
    let t: Double
    let v: Double
    var date: Date { Date(timeIntervalSince1970: t) }
}

struct Series: Decodable, Identifiable {
    let key: String
    let label: String
    let points: [SeriesPoint]
    var id: String { key }
}

struct Timeseries: Decodable {
    let range: String
    let step: Double
    let series: [Series]
}

struct ComponentStatus: Decodable { let ok: Bool; let error: String? }
struct WebhookStats: Decodable { let received: Int; let secretConfigured: Bool }
struct ServerStatus: Decodable {
    let stalwart: ComponentStatus
    let victoriametrics: ComponentStatus
    let victorialogs: ComponentStatus?
    let webhook: WebhookStats?
    let version: String?
}

struct Me: Decodable {
    let user: String
    let edition: String?
    let stalwartUrl: String?
    let version: String?
}

// MARK: Mails und Ereignisse

typealias Event = [String: String]

extension Dictionary where Key == String, Value == String {
    var eventType: String { self["event"] ?? "" }
    var group: String { self["group"] ?? "" }
    var date: Date {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        if let d = f.date(from: self["_time"] ?? "") { return d }
        f.formatOptions = [.withInternetDateTime]
        return f.date(from: self["_time"] ?? "") ?? Date(timeIntervalSince1970: 0)
    }
    var stableID: String { (self["eventId"] ?? "") + (self["_time"] ?? "") + eventType }
}

struct Mail: Decodable, Identifiable, Hashable {
    let id: String
    let time: Date
    let direction: String
    let from: String
    let to: String
    let size: String?
    let remoteIp: String?
    let helo: String?
    let status: String
    let statusText: String
    let detail: String?
    let queueId: String?
    let spanId: String?
}

struct MailPage: Decodable {
    let mails: [Mail]
    let hasMore: Bool
    let next: Date?
}

struct EventsResponse: Decodable { let events: [Event] }
struct LiveResponse: Decodable { let seq: UInt64; let events: [Event] }

// MARK: Sicherheit

struct CountItem: Decodable, Identifiable, Hashable {
    let key: String
    let count: Int
    /// Name des Reverse-Proxys, wenn `key` dessen IP ist (z. B. "Caddy").
    let proxy: String?
    var id: String { key }
}

struct SecurityReport: Decodable {
    let topIps: [CountItem]
    let topAccounts: [CountItem]
    let failedDomains: [CountItem]
    let bans: [Event]
    let errors: [String]?
}

// MARK: Alarme

struct AlertRule: Codable, Hashable {
    var enabled: Bool
    var threshold: Double?
}

struct AlertConfig: Codable {
    var gotifyUrl: String
    var gotifyToken: String?
    var remindHours: Int
    var notifyResolve: Bool
    var rules: [String: AlertRule]
}

struct AlertRuleInfo: Decodable, Identifiable {
    let key: String
    let label: String
    let hint: String
    let unit: String?
    let eventOnly: Bool?
    var id: String { key }
}

struct AlertRuleState: Decodable {
    let firing: Bool
    let since: Date?
    let value: Double
    let detail: String?
    let error: String?
}

struct AlertHistory: Decodable, Hashable {
    let time: Date
    let rule: String
    let title: String
    let message: String
    let resolved: Bool?
    let sent: Bool
    let error: String?
}

struct AlertsResponse: Decodable {
    let config: AlertConfig
    let tokenSet: Bool
    let rules: [AlertRuleInfo]
    let state: [String: AlertRuleState]
    let history: [AlertHistory]
    let persistence: String?
}

struct OKResponse: Decodable { let ok: Bool? }
