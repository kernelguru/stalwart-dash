import SwiftUI

/// Alarm-Einstellungen (Gotify). Antwort der API: AlertsResponse.
struct AlertSettingsView: View {
    @Environment(AppState.self) private var state
    @State private var view: AlertsResponse?
    @State private var cfg: AlertConfig?
    @State private var token = ""
    @State private var error: String?
    @State private var toast: String?
    @State private var toastBad = false
    @State private var busy = false

    var body: some View {
        Form {
            if let error { ErrorBanner(text: error).listRowBackground(Color.clear) }
            if let v = view, cfg != nil {
                if let p = v.persistence { ErrorBanner(text: p).listRowBackground(Color.clear) }
                Section {
                    TextField("https://gotify.klemenz.me", text: binding(\.gotifyUrl))
                        .keyboardType(.URL).textInputAutocapitalization(.never).autocorrectionDisabled()
                    SecureField(v.tokenSet ? "App-Token (gesetzt)" : "App-Token", text: $token)
                    Stepper("Erinnerung alle \(cfg!.remindHours) Std.", value: binding(\.remindHours), in: 0...168)
                    Toggle("Entwarnung schicken", isOn: binding(\.notifyResolve))
                } header: {
                    Text("Gotify")
                } footer: {
                    Text("Erinnerung 0 = nur beim Auftreten. Aufs iPhone kommen die Alarme mit der App iGotify.")
                }

                Section("Regeln") {
                    ForEach(v.rules) { r in
                        RuleRow(info: r, rule: ruleBinding(r.key), state: v.state[r.key])
                    }
                }

                Section {
                    Button { Task { await save() } } label: { Label("Speichern", systemImage: "square.and.arrow.down") }
                        .disabled(busy)
                    Button { Task { await test() } } label: { Label("Testnachricht senden", systemImage: "paperplane") }
                        .disabled(busy || !v.tokenSet || cfg!.gotifyUrl.isEmpty)
                }

                if !v.history.isEmpty {
                    Section("Letzte Alarme") {
                        ForEach(v.history.prefix(30), id: \.self) { h in
                            VStack(alignment: .leading, spacing: 3) {
                                HStack {
                                    Text(h.title).font(.subheadline.weight(.semibold))
                                    Spacer()
                                    Text(Fmt.dateTime(h.time)).font(.caption).foregroundStyle(.secondary)
                                }
                                Text(h.message).font(.caption).foregroundStyle(.secondary)
                                if let e = h.error { Text("Nicht gesendet: \(e)").font(.caption).foregroundStyle(Color.pwRose) }
                            }
                        }
                    }
                }
            } else if error == nil {
                ProgressView().frame(maxWidth: .infinity)
            }
        }
        .scrollContentBackground(.hidden)
        .navigationTitle("Alarme")
        .banner($toast, bad: toastBad)
        .task { await load() }
        .refreshable { await load() }
    }

    private func binding<T>(_ kp: WritableKeyPath<AlertConfig, T>) -> Binding<T> {
        Binding(get: { cfg![keyPath: kp] }, set: { cfg![keyPath: kp] = $0 })
    }

    private func ruleBinding(_ key: String) -> Binding<AlertRule> {
        Binding(get: { cfg?.rules[key] ?? AlertRule(enabled: false, threshold: 0) }, set: { cfg?.rules[key] = $0 })
    }

    private func load() async {
        do {
            let v: AlertsResponse = try await state.api.get("/api/v1/alerts")
            view = v
            cfg = v.config
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func save() async {
        guard var c = cfg else { return }
        busy = true
        defer { busy = false }
        c.gotifyToken = token
        do {
            let v: AlertsResponse = try await state.api.put("/api/v1/alerts", body: c)
            view = v
            cfg = v.config
            token = ""
            show("Gespeichert")
        } catch {
            show(error.localizedDescription, bad: true)
        }
    }

    private func test() async {
        busy = true
        defer { busy = false }
        do {
            let _: OKResponse = try await state.api.post("/api/v1/alerts/test", body: [String: String]())
            show("Testnachricht geschickt")
        } catch {
            show(error.localizedDescription, bad: true)
        }
    }

    private func show(_ t: String, bad: Bool = false) {
        toastBad = bad
        toast = t
    }
}

private struct RuleRow: View {
    let info: AlertRuleInfo
    @Binding var rule: AlertRule
    let state: AlertRuleState?

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Toggle(isOn: $rule.enabled) {
                VStack(alignment: .leading, spacing: 2) {
                    Text(info.label)
                    Text(info.hint).font(.caption).foregroundStyle(.secondary)
                }
            }
            HStack {
                if let unit = info.unit, rule.enabled {
                    TextField("Schwelle", value: Binding(get: { rule.threshold ?? 0 }, set: { rule.threshold = $0 }), format: .number)
                        .keyboardType(.numberPad)
                        .frame(width: 80)
                        .textFieldStyle(.roundedBorder)
                    Text(unit).font(.caption).foregroundStyle(.secondary)
                }
                Spacer()
                if rule.enabled {
                    if let s = state, s.error != nil {
                        StatusPill(text: "Messfehler", color: .pwOrange)
                    } else if let s = state, s.firing {
                        StatusPill(text: "Alarm", color: .pwRose)
                    } else if info.eventOnly != true {
                        StatusPill(text: info.unit != nil && state != nil ? "OK · \(Int(state!.value))" : "OK", color: .pwGreen)
                    }
                }
            }
        }
        .padding(.vertical, 2)
    }
}
