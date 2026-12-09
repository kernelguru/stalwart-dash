import SwiftUI

struct LoginView: View {
    @Environment(AppState.self) private var state
    @State private var server = "https://dash.klemenz.me"
    @State private var username = ""
    @State private var password = ""
    @State private var apiKey = ""
    @State private var useKey = false
    @State private var busy = false
    @State private var error: String?

    var body: some View {
        ScrollView {
            VStack(spacing: 22) {
                VStack(spacing: 10) {
                    Image(systemName: "envelope.badge.shield.half.filled")
                        .font(.system(size: 54, weight: .semibold))
                        .foregroundStyle(LinearGradient(colors: [.pwBlue, .pwViolet], startPoint: .topLeading, endPoint: .bottomTrailing))
                    Text("Postwart").font(.largeTitle.bold())
                    Text("Mit dem Stalwart-Admin-Konto anmelden")
                        .font(.subheadline).foregroundStyle(.secondary)
                }
                .padding(.top, 40)

                VStack(spacing: 14) {
                    LabeledField("Dashboard-Adresse", systemImage: "link") {
                        TextField("https://dash.example.org", text: $server)
                            .keyboardType(.URL).textContentType(.URL)
                            .textInputAutocapitalization(.never).autocorrectionDisabled()
                    }
                    Picker("Anmeldung", selection: $useKey) {
                        Text("Passwort").tag(false)
                        Text("API-Schlüssel").tag(true)
                    }
                    .pickerStyle(.segmented)

                    if useKey {
                        LabeledField("API-Schlüssel", systemImage: "key") {
                            SecureField("API_…", text: $apiKey)
                        }
                    } else {
                        LabeledField("Benutzer", systemImage: "person") {
                            TextField("admin", text: $username)
                                .textContentType(.username)
                                .textInputAutocapitalization(.never).autocorrectionDisabled()
                        }
                        LabeledField("Passwort", systemImage: "lock") {
                            SecureField("", text: $password).textContentType(.password)
                        }
                    }
                }
                .padding(18)
                .glassEffect(.regular, in: .rect(cornerRadius: 24))

                if let error { ErrorBanner(text: error) }

                Button {
                    Task { await login() }
                } label: {
                    HStack {
                        if busy { ProgressView().tint(.white) }
                        Text("Anmelden").bold()
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 6)
                }
                .buttonStyle(.glassProminent)
                .disabled(busy || server.isEmpty || (useKey ? apiKey.isEmpty : (username.isEmpty || password.isEmpty)))

                Text("Zugangsdaten bleiben nur im Schlüsselbund dieses iPhones.")
                    .font(.footnote).foregroundStyle(.secondary)
            }
            .padding(20)
        }
        .scrollDismissesKeyboard(.interactively)
    }

    private func login() async {
        busy = true
        error = nil
        defer { busy = false }
        var s = server.trimmingCharacters(in: .whitespacesAndNewlines)
        if !s.lowercased().hasPrefix("http") { s = "https://" + s }
        let c = Credentials(server: s, username: useKey ? "" : username, password: useKey ? "" : password, apiKey: useKey ? apiKey : "")
        do {
            try await state.login(c)
        } catch {
            self.error = error.localizedDescription
        }
    }
}

struct LabeledField<Content: View>: View {
    let title: String
    let systemImage: String
    @ViewBuilder let content: Content

    init(_ title: String, systemImage: String, @ViewBuilder content: () -> Content) {
        self.title = title
        self.systemImage = systemImage
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text(title).font(.caption.weight(.medium)).foregroundStyle(.secondary)
            HStack(spacing: 10) {
                Image(systemName: systemImage).foregroundStyle(.secondary).frame(width: 20)
                content
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 11)
            .background(.black.opacity(0.25), in: .rect(cornerRadius: 12))
            .overlay(RoundedRectangle(cornerRadius: 12).stroke(.white.opacity(0.1)))
        }
    }
}
