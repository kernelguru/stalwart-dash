import SwiftUI

struct ManageView: View {
    @Environment(AppState.self) private var state
    @State private var status: ServerStatus?

    var body: some View {
        List {
            Section {
                HStack(spacing: 14) {
                    Image(systemName: "server.rack")
                        .font(.title2)
                        .foregroundStyle(LinearGradient(colors: [.pwBlue, .pwViolet], startPoint: .topLeading, endPoint: .bottomTrailing))
                        .frame(width: 44, height: 44)
                        .background(.white.opacity(0.06), in: .rect(cornerRadius: 12))
                    VStack(alignment: .leading, spacing: 4) {
                        Text(state.me?.stalwartUrl?.replacingOccurrences(of: "https://", with: "").replacingOccurrences(of: "http://", with: "") ?? "Stalwart")
                            .font(.headline)
                        HStack(spacing: 10) {
                            dot("Stalwart", status?.stalwart.ok)
                            dot("Metriken", status?.victoriametrics.ok)
                            dot("Ereignisse", status.map { ($0.webhook?.received ?? 0) > 0 })
                        }
                    }
                }
                .padding(.vertical, 4)
            }

            Section("Überwachen") {
                NavigationLink { SecurityView() } label: { Label("Sicherheit", systemImage: "shield.lefthalf.filled") }
                NavigationLink { AlertSettingsView() } label: { Label("Alarme (Gotify)", systemImage: "bell.badge") }
                NavigationLink { QueueView() } label: { Label("Queue", systemImage: "tray.full") }
            }
            Section("Verwalten") {
                NavigationLink { AccountsView() } label: { Label("Konten & Postfächer", systemImage: "person.2") }
                NavigationLink { DomainsView() } label: { Label("Domains", systemImage: "globe") }
                NavigationLink { ExchangeView() } label: { Label("Exchange", systemImage: "iphone.gen3") }
            }
            Section("App") {
                NavigationLink { AppSettingsView() } label: { Label("Einstellungen", systemImage: "gearshape") }
            }
            Section {
                Text("Alle Server-Einstellungen lassen sich in der Web-GUI unter „Server-Einstellungen“ bearbeiten.")
                    .font(.footnote).foregroundStyle(.secondary)
            }
            .listRowBackground(Color.clear)
        }
        .scrollContentBackground(.hidden)
        .navigationTitle("Verwalten")
        .task { status = try? await state.api.get("/api/v1/status") }
        .refreshable { status = try? await state.api.get("/api/v1/status") }
    }

    private func dot(_ label: String, _ ok: Bool?) -> some View {
        HStack(spacing: 4) {
            Circle().fill(ok == nil ? Color.secondary : ok! ? Color.pwGreen : Color.pwRose).frame(width: 7, height: 7)
            Text(label).font(.caption).foregroundStyle(.secondary)
        }
    }
}

struct AppSettingsView: View {
    @Environment(AppState.self) private var state
    @State private var confirmLogout = false

    var body: some View {
        @Bindable var s = state
        List {
            Section("Konto") {
                LabeledContent("Benutzer", value: state.me?.user ?? "—")
                LabeledContent("Dashboard", value: state.api.credentials?.server ?? "—")
                if let e = state.me?.edition { LabeledContent("Stalwart", value: e) }
                if let v = state.me?.version { LabeledContent("Backend", value: v) }
            }
            Section {
                Toggle("Mit Face ID schützen", isOn: $s.faceIDLock)
            } footer: {
                Text("Fragt beim Zurückkehren in die App nach Face ID oder dem Gerätecode.")
            }
            Section {
                Button("Abmelden", role: .destructive) { confirmLogout = true }
            } footer: {
                Text("Entfernt die Zugangsdaten aus dem Schlüsselbund.")
            }
            Section {
                LabeledContent("App", value: (Bundle.main.infoDictionary?["CFBundleShortVersionString"] as? String) ?? "")
            }
        }
        .scrollContentBackground(.hidden)
        .navigationTitle("Einstellungen")
        .confirmationDialog("Wirklich abmelden?", isPresented: $confirmLogout, titleVisibility: .visible) {
            Button("Abmelden", role: .destructive) { Task { await state.logout() } }
        }
    }
}
