import SwiftUI

private let GB = 1024.0 * 1024 * 1024

struct AccountsView: View {
    @Environment(AppState.self) private var state
    @State private var accounts: [JSONValue] = []
    @State private var lists: [JSONValue] = []
    @State private var domains: [JSONValue] = []
    @State private var tab = "User"
    @State private var search = ""
    @State private var error: String?
    @State private var loading = true
    @State private var editing: EditTarget?

    struct EditTarget: Identifiable {
        let id = UUID()
        let item: JSONValue?
        let kind: String // User, Group, List
    }

    private var shown: [JSONValue] {
        let source = tab == "List" ? lists : accounts.filter { ($0.typeName ?? "User") == tab }
        let needle = search.lowercased()
        guard !needle.isEmpty else { return source }
        return source.filter { a in
            [a["name"]?.string, a["emailAddress"]?.string, a["description"]?.string].compactMap { $0 }
                .joined(separator: " ").lowercased().contains(needle)
        }
    }

    var body: some View {
        List {
            Picker("Art", selection: $tab) {
                Text("Benutzer").tag("User"); Text("Gruppen").tag("Group"); Text("Verteiler").tag("List")
            }
            .pickerStyle(.segmented)
            .listRowBackground(Color.clear)

            if let error { ErrorBanner(text: error).listRowBackground(Color.clear) }
            if !loading && domains.isEmpty { ErrorBanner(text: "Lege zuerst eine Domain an.", info: true).listRowBackground(Color.clear) }

            ForEach(shown, id: \.self) { a in
                Button { editing = EditTarget(item: a, kind: tab) } label: { AccountRow(item: a, kind: tab, domains: domains) }
                    .listRowBackground(Color.white.opacity(0.03))
            }
            if !loading && shown.isEmpty { Text("Keine Einträge.").foregroundStyle(.secondary).listRowBackground(Color.clear) }
        }
        .scrollContentBackground(.hidden)
        .overlay { if loading { ProgressView() } }
        .navigationTitle("Konten")
        .searchable(text: $search, prompt: "Name, Adresse …")
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Button { editing = EditTarget(item: nil, kind: tab) } label: { Image(systemName: "plus") }
                    .disabled(domains.isEmpty)
            }
        }
        .sheet(item: $editing) { t in
            NavigationStack {
                if t.kind == "List" {
                    MailingListEditor(item: t.item, domains: domains) { Task { await load() } }
                } else {
                    AccountEditor(item: t.item, kind: t.kind, domains: domains,
                                  groups: accounts.filter { $0.typeName == "Group" }) { Task { await load() } }
                }
            }
        }
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        do {
            async let a = state.api.list("Account")
            async let d = state.api.list("Domain")
            let m = (try? await state.api.list("MailingList")) ?? []
            accounts = try await a
            domains = try await d
            lists = m
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
        loading = false
    }
}

private struct AccountRow: View {
    let item: JSONValue
    let kind: String
    let domains: [JSONValue]

    var body: some View {
        HStack(spacing: 12) {
            ZStack {
                RoundedRectangle(cornerRadius: 11).fill(LinearGradient(colors: [.pwBlue.opacity(0.35), .pwViolet.opacity(0.35)], startPoint: .topLeading, endPoint: .bottomTrailing))
                if kind == "User" {
                    Text(String((item["description"]?.string ?? item["name"]?.string ?? "?").prefix(1)).uppercased()).bold()
                } else {
                    Image(systemName: kind == "Group" ? "person.2.fill" : "list.bullet")
                }
            }
            .frame(width: 40, height: 40)
            VStack(alignment: .leading, spacing: 4) {
                HStack {
                    Text(item["description"]?.string.flatMap { $0.isEmpty ? nil : $0 } ?? item["name"]?.string ?? "—").font(.subheadline.weight(.semibold))
                    if item["roles"]?.typeName == "Admin" { StatusPill(text: "Admin", color: .pwViolet) }
                }
                Text(item["emailAddress"]?.string ?? "").font(.caption).foregroundStyle(.secondary)
                if kind == "List" {
                    Text("\(item["recipients"]?.setKeys.count ?? 0) Empfänger").font(.caption2).foregroundStyle(.tertiary)
                } else {
                    QuotaLine(used: item["usedDiskQuota"]?.double ?? 0, max: item["quotas"]?["maxDiskQuota"]?.double)
                }
            }
        }
        .foregroundStyle(.primary)
    }
}

private struct QuotaLine: View {
    let used: Double
    let max: Double?

    var body: some View {
        if let max, max > 0 {
            VStack(alignment: .leading, spacing: 3) {
                ProgressView(value: Swift.min(used, max), total: max).tint(used / max > 0.9 ? .pwRose : .pwBlue)
                Text("\(Fmt.bytes(used)) von \(Fmt.bytes(max))").font(.caption2).foregroundStyle(.tertiary)
            }
        } else {
            Text("\(Fmt.bytes(used)) · unbegrenzt").font(.caption2).foregroundStyle(.tertiary)
        }
    }
}

// MARK: Bearbeiten

struct AccountEditor: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    let item: JSONValue?
    let kind: String
    let domains: [JSONValue]
    let groups: [JSONValue]
    let onSaved: () -> Void

    @State private var name = ""
    @State private var domainId = ""
    @State private var description = ""
    @State private var password = ""
    @State private var role = "User"
    @State private var quotaGb = ""
    @State private var aliases: [String] = []
    @State private var newAlias = ""
    @State private var memberOf: Set<String> = []
    @State private var error: String?
    @State private var busy = false
    @State private var confirmDelete = false

    private var isNew: Bool { item == nil }

    var body: some View {
        Form {
            if let error { ErrorBanner(text: error).listRowBackground(Color.clear) }
            Section("Adresse") {
                TextField("Name (vor dem @)", text: $name)
                    .textInputAutocapitalization(.never).autocorrectionDisabled()
                    .disabled(!isNew)
                Picker("Domain", selection: $domainId) {
                    ForEach(domains, id: \.self) { d in Text(d["name"]?.string ?? "").tag(d["id"]?.string ?? "") }
                }
                .disabled(!isNew)
                TextField("Anzeigename / Beschreibung", text: $description)
            }
            if kind == "User" {
                Section {
                    SecureField(isNew ? "Passwort" : "Neues Passwort (optional)", text: $password)
                    if role == "Custom" {
                        LabeledContent("Rolle", value: "Eigene Rolle")
                    } else {
                        Picker("Rolle", selection: $role) {
                            Text("Benutzer").tag("User")
                            Text("Administrator").tag("Admin")
                        }
                    }
                } header: { Text("Zugang") } footer: {
                    if !isNew { Text("Beim Passwortwechsel bleiben App-Passwörter und API-Schlüssel erhalten.") }
                }
            }
            Section {
                TextField("Speicherplatz in GB (leer = unbegrenzt)", text: $quotaGb).keyboardType(.decimalPad)
            }
            Section("Aliase") {
                ForEach(aliases, id: \.self) { a in Text(a) }
                    .onDelete { aliases.remove(atOffsets: $0) }
                HStack {
                    TextField("alias@domain", text: $newAlias)
                        .textInputAutocapitalization(.never).autocorrectionDisabled().keyboardType(.emailAddress)
                    Button("Hinzufügen") {
                        let v = newAlias.trimmingCharacters(in: .whitespaces)
                        if !v.isEmpty, !aliases.contains(v) { aliases.append(v) }
                        newAlias = ""
                    }
                    .disabled(newAlias.isEmpty)
                }
            }
            if kind == "User" && !groups.isEmpty {
                Section("Gruppen") {
                    ForEach(groups, id: \.self) { g in
                        let id = g["id"]?.string ?? ""
                        Toggle(g["emailAddress"]?.string ?? g["name"]?.string ?? id, isOn: Binding(
                            get: { memberOf.contains(id) },
                            set: { if $0 { memberOf.insert(id) } else { memberOf.remove(id) } }
                        ))
                    }
                }
            }
            if !isNew {
                Section {
                    Button("Konto löschen", role: .destructive) { confirmDelete = true }
                }
            }
        }
        .navigationTitle(isNew ? (kind == "Group" ? "Neue Gruppe" : "Neues Konto") : (item?["emailAddress"]?.string ?? "Konto"))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .cancellationAction) { Button("Abbrechen") { dismiss() } }
            ToolbarItem(placement: .confirmationAction) {
                Button("Sichern") { Task { await save() } }.disabled(busy)
            }
        }
        .confirmationDialog("Konto samt Postfach löschen?", isPresented: $confirmDelete, titleVisibility: .visible) {
            Button("Löschen", role: .destructive) { Task { await remove() } }
        }
        .onAppear(perform: fill)
    }

    private func fill() {
        domainId = item?["domainId"]?.string ?? domains.first?["id"]?.string ?? ""
        guard let a = item else { return }
        name = a["name"]?.string ?? ""
        description = a["description"]?.string ?? ""
        role = a["roles"]?.typeName ?? "User"
        if let q = a["quotas"]?["maxDiskQuota"]?.double { quotaGb = String(format: "%g", (q / GB * 100).rounded() / 100) }
        aliases = a["aliases"]?.listValues.map { aliasText($0) } ?? []
        memberOf = Set(a["memberGroupIds"]?.setKeys ?? [])
    }

    private func aliasText(_ al: JSONValue) -> String {
        let d = domains.first { $0["id"]?.string == al["domainId"]?.string }
        return "\(al["name"]?.string ?? "")@\(d?["name"]?.string ?? al["domainId"]?.string ?? "")"
    }

    private func aliasValue(_ text: String) throws -> JSONValue {
        let parts = text.split(separator: "@", maxSplits: 1).map(String.init)
        guard parts.count == 2, let d = domains.first(where: { $0["name"]?.string == parts[1] || ($0["aliases"]?.setKeys.contains(parts[1]) ?? false) }) else {
            throw APIError(status: 0, message: "Alias \(text): Domain ist in Stalwart nicht angelegt")
        }
        return .object(["name": .string(parts[0]), "domainId": d["id"] ?? .null, "enable": true])
    }

    private func save() async {
        busy = true
        defer { busy = false }
        do {
            let aliasList = JSONValue.list(try aliases.map(aliasValue))
            var quotas = item?["quotas"]?.object ?? [:]
            if let gb = Double(quotaGb.replacingOccurrences(of: ",", with: ".")), gb > 0 {
                quotas["maxDiskQuota"] = .number((gb * GB).rounded())
            } else {
                quotas.removeValue(forKey: "maxDiskQuota")
            }
            let desc: JSONValue = description.isEmpty ? .null : .string(description)

            if isNew {
                guard !name.isEmpty else { throw APIError(status: 0, message: "Name fehlt") }
                var v: [String: JSONValue] = [
                    "@type": .string(kind), "name": .string(name.trimmingCharacters(in: .whitespaces)),
                    "domainId": .string(domainId), "description": desc, "aliases": aliasList,
                    "quotas": .object(quotas), "permissions": .variant("Inherit"),
                ]
                if kind == "User" {
                    guard !password.isEmpty else { throw APIError(status: 0, message: "Passwort fehlt") }
                    v["credentials"] = .list([.variant("Password", ["secret": .string(password)])])
                    v["roles"] = .variant(role)
                    v["memberGroupIds"] = .set(Array(memberOf))
                    v["encryptionAtRest"] = .variant("Disabled")
                }
                try await state.api.set("Account", create: .object(v))
            } else if let id = item?["id"]?.string {
                var patch: [String: JSONValue] = ["description": desc, "aliases": aliasList, "quotas": .object(quotas)]
                if kind == "User" {
                    patch["memberGroupIds"] = .set(Array(memberOf))
                    if role != "Custom" { patch["roles"] = .variant(role) }
                    if !password.isEmpty {
                        // Nur den Passwort-Eintrag ersetzen.
                        let creds = item?["credentials"]
                        var idx = String(creds?.listValues.count ?? 0)
                        if case .object(let o)? = creds, let k = o.first(where: { $0.value.typeName == "Password" })?.key { idx = k }
                        if case .array(let a)? = creds, let i = a.firstIndex(where: { $0.typeName == "Password" }) { idx = String(i) }
                        patch["credentials/\(idx)"] = .variant("Password", ["secret": .string(password)])
                    }
                }
                try await state.api.set("Account", update: [id: .object(patch)])
            }
            onSaved()
            dismiss()
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func remove() async {
        guard let id = item?["id"]?.string else { return }
        do {
            try await state.api.set("Account", destroy: [id])
            onSaved()
            dismiss()
        } catch {
            self.error = error.localizedDescription
        }
    }
}

struct MailingListEditor: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    let item: JSONValue?
    let domains: [JSONValue]
    let onSaved: () -> Void

    @State private var name = ""
    @State private var domainId = ""
    @State private var description = ""
    @State private var recipients: [String] = []
    @State private var newRecipient = ""
    @State private var error: String?
    @State private var confirmDelete = false

    var body: some View {
        Form {
            if let error { ErrorBanner(text: error).listRowBackground(Color.clear) }
            Section("Adresse") {
                TextField("Name (vor dem @)", text: $name).textInputAutocapitalization(.never).disabled(item != nil)
                Picker("Domain", selection: $domainId) {
                    ForEach(domains, id: \.self) { d in Text(d["name"]?.string ?? "").tag(d["id"]?.string ?? "") }
                }
                .disabled(item != nil)
                TextField("Beschreibung", text: $description)
            }
            Section("Empfänger") {
                ForEach(recipients, id: \.self) { Text($0) }.onDelete { recipients.remove(atOffsets: $0) }
                HStack {
                    TextField("adresse@example.org", text: $newRecipient)
                        .textInputAutocapitalization(.never).keyboardType(.emailAddress).autocorrectionDisabled()
                    Button("Hinzufügen") {
                        let v = newRecipient.trimmingCharacters(in: .whitespaces)
                        if !v.isEmpty, !recipients.contains(v) { recipients.append(v) }
                        newRecipient = ""
                    }
                    .disabled(newRecipient.isEmpty)
                }
            }
            if item != nil {
                Section { Button("Verteiler löschen", role: .destructive) { confirmDelete = true } }
            }
        }
        .navigationTitle(item?["emailAddress"]?.string ?? "Neuer Verteiler")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .cancellationAction) { Button("Abbrechen") { dismiss() } }
            ToolbarItem(placement: .confirmationAction) { Button("Sichern") { Task { await save() } } }
        }
        .confirmationDialog("Verteiler löschen?", isPresented: $confirmDelete, titleVisibility: .visible) {
            Button("Löschen", role: .destructive) { Task { await remove() } }
        }
        .onAppear {
            domainId = item?["domainId"]?.string ?? domains.first?["id"]?.string ?? ""
            name = item?["name"]?.string ?? ""
            description = item?["description"]?.string ?? ""
            recipients = item?["recipients"]?.setKeys ?? []
        }
    }

    private func save() async {
        let base: [String: JSONValue] = ["description": description.isEmpty ? .null : .string(description), "recipients": .set(recipients)]
        do {
            if let id = item?["id"]?.string {
                try await state.api.set("MailingList", update: [id: .object(base)])
            } else {
                var v = base
                v["name"] = .string(name)
                v["domainId"] = .string(domainId)
                v["aliases"] = .object([:])
                try await state.api.set("MailingList", create: .object(v))
            }
            onSaved()
            dismiss()
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func remove() async {
        guard let id = item?["id"]?.string else { return }
        do {
            try await state.api.set("MailingList", destroy: [id])
            onSaved()
            dismiss()
        } catch {
            self.error = error.localizedDescription
        }
    }
}
