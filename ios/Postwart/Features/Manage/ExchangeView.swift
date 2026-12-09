import SwiftUI

struct ExchangeView: View {
    @Environment(AppState.self) private var state
    @State private var loaded = false
    @State private var enable = false
    @State private var ews = "exchange2016"
    @State private var maxDevices = 16
    @State private var heartbeatMin = 59
    @State private var requestMb = 50
    @State private var objectKb = 256
    @State private var error: String?
    @State private var toast: String?
    @State private var toastBad = false

    private let versions = [("exchange2010Sp2", "Exchange 2010 SP2"), ("exchange2013", "Exchange 2013"),
                            ("exchange2013Sp1", "Exchange 2013 SP1"), ("exchange2016", "Exchange 2016")]

    var body: some View {
        Form {
            if let error { ErrorBanner(text: error).listRowBackground(Color.clear) }
            if loaded {
                Section {
                    Toggle("Exchange, ActiveSync und Autodiscover", isOn: $enable)
                } footer: {
                    Text("Damit verbinden sich Outlook und das iPhone (Konto-Typ „Exchange“) direkt mit Mail, Kalender und Kontakten.")
                }
                Section("Einstellungen") {
                    Picker("EWS-Version", selection: $ews) { ForEach(versions, id: \.0) { Text($0.1).tag($0.0) } }
                    Stepper("Geräte pro Konto: \(maxDevices)", value: $maxDevices, in: 1...1024)
                    Stepper("Heartbeat: \(heartbeatMin) Min.", value: $heartbeatMin, in: 1...59)
                    Stepper("Anfragegröße: \(requestMb) MB", value: $requestMb, in: 1...4096)
                    Stepper("Objektgröße: \(objectKb) KB", value: $objectKb, in: 16...1_048_576, step: 16)
                }
                Section {
                    Button { Task { await save() } } label: { Label("Speichern", systemImage: "square.and.arrow.down") }
                }
                Section("Hinweise") {
                    Text("Autodiscover braucht passende DNS-Einträge, siehe Domains › DNS-Einträge.")
                    Text("Eine Liste verbundener ActiveSync-Geräte bietet die Stalwart-API nicht an.")
                }
                .font(.footnote).foregroundStyle(.secondary)
            } else if error == nil {
                ProgressView().frame(maxWidth: .infinity)
            }
        }
        .scrollContentBackground(.hidden)
        .navigationTitle("Exchange")
        .banner($toast, bad: toastBad)
        .task { await load() }
    }

    private func load() async {
        do {
            let x = try await state.api.get("Exchange", ids: ["singleton"]).first ?? .object([:])
            enable = x["enable"]?.bool ?? false
            ews = x["ewsVersion"]?.string ?? "exchange2016"
            maxDevices = Int(x["maxDevices"]?.double ?? 16)
            heartbeatMin = max(1, min(59, Int(((x["maxHeartbeat"]?.double ?? 3_540_000) / 60_000).rounded())))
            requestMb = Int(((x["maxRequestSize"]?.double ?? 52_428_800) / 1_048_576).rounded())
            objectKb = Int(((x["maxObjectSize"]?.double ?? 262_144) / 1024).rounded())
            loaded = true
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func save() async {
        let patch: JSONValue = .object([
            "enable": .bool(enable),
            "ewsVersion": .string(ews),
            "maxDevices": .number(Double(maxDevices)),
            "maxHeartbeat": .number(Double(heartbeatMin * 60_000)),
            "maxRequestSize": .number(Double(requestMb * 1_048_576)),
            "maxObjectSize": .number(Double(objectKb * 1024)),
        ])
        do {
            try await state.api.set("Exchange", update: ["singleton": patch])
            toastBad = false
            toast = "Gespeichert"
        } catch {
            toastBad = true
            toast = error.localizedDescription
        }
    }
}
