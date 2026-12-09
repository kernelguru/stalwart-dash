import SwiftUI
import LocalAuthentication

@MainActor
@Observable
final class AppState {
    let api = APIClient()
    var me: Me?
    var phase: Phase = .starting
    var locked = false

    enum Phase { case starting, loggedOut, ready }

    var faceIDLock: Bool = UserDefaults.standard.object(forKey: "faceIDLock") as? Bool ?? true {
        didSet { UserDefaults.standard.set(faceIDLock, forKey: "faceIDLock") }
    }

    init() {
        api.onLoggedOut = { [weak self] in self?.phase = .loggedOut }
    }

    func start() async {
        guard let c = Keychain.load() else {
            phase = .loggedOut
            return
        }
        api.credentials = c
        if faceIDLock { locked = true }
        do {
            try await api.login(c)
            me = try await api.get("/api/v1/auth/me")
            phase = .ready
        } catch {
            // Server gerade nicht erreichbar: trotzdem in die App, Ansichten zeigen den Fehler.
            phase = .ready
        }
        if faceIDLock { await unlock() }
    }

    func login(_ c: Credentials) async throws {
        try await api.login(c)
        Keychain.save(c)
        me = try? await api.get("/api/v1/auth/me")
        locked = false
        phase = .ready
    }

    func logout() async {
        await api.logout()
        Keychain.delete()
        me = nil
        phase = .loggedOut
    }

    func lockIfNeeded() {
        if faceIDLock && phase == .ready { locked = true }
    }

    func unlock() async {
        let ctx = LAContext()
        var err: NSError?
        guard ctx.canEvaluatePolicy(.deviceOwnerAuthentication, error: &err) else {
            locked = false
            return
        }
        do {
            let ok = try await ctx.evaluatePolicy(.deviceOwnerAuthentication, localizedReason: "Zugang zu Postwart entsperren")
            if ok { locked = false }
        } catch {
            locked = true
        }
    }
}
