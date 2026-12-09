import SwiftUI

struct DomainsView: View {
    @Environment(AppState.self) private var state
    @State private var domains: [JSONValue] = []
    @State private var error: String?
    @State private var loading = true
    @State private var creating = false

    var body: some View {
        List {
            if let error { ErrorBanner(text: error).listRowBackground(Color.clear) }
            ForEach(domains, id: \.self) { d in
                NavigationLink {
                    DomainDetail(domain: d) { Task { await load() } }
                } label: {
                    VStack(alignment: .leading, spacing: 4) {
                        HStack {
                            Text(d["name"]?.string ?? "").font(.subheadline.weight(.semibold))
                            Spacer()
                            StatusPill(text: d["enable"]?.bool == false ? "Inaktiv" : "Aktiv", color: d["enable"]?.bool == false ? .secondary : .pwGreen)
                        }
                        let aliases = d["aliases"]?.setKeys ?? []
                        if !aliases.isEmpty { Text("+ " + aliases.joined(separator: ", ")).font(.caption).foregroundStyle(.secondary) }
                        if let c = d["catchAllAddress"]?.string { Text("Catch-all: \(c)").font(.caption2).foregroundStyle(.tertiary) }
                    }
                }
                .listRowBackground(Color.white.opacity(0.03))
            }
            if !loading && domains.isEmpty { Text("Noch keine Domain angelegt.").foregroundStyle(.secondary).listRowBackground(Color.clear) }
        }
        .scrollContentBackground(.hidden)
        .overlay { if loading { ProgressView() } }
        .navigationTitle("Domains")
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) { Button { creating = true } label: { Image(systemName: "plus") } }
        }
        .sheet(isPresented: $creating) {
            NavigationStack { DomainEditor(domain: nil) { Task { await load() } } }
        }
        .task { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        do {
            domains = try await state.api.list("Domain")
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
        loading = false
    }
}

private struct DomainDetail: View {
    let domain: JSONValue
    let onSaved: () -> Void
    @State private var editing = false
    @State private var copied: String?

    private let modeText = ["Automatic": "automatisch", "Manual": "manuell"]

    var body: some View {
        List {
            Section("Verwaltung") {
                LabeledContent("DKIM", value: modeText[domain["dkimManagement"]?.typeName ?? ""] ?? "—")
                LabeledContent("DNS", value: modeText[domain["dnsManagement"]?.typeName ?? ""] ?? "—")
                LabeledContent("Zertifikat", value: modeText[domain["certificateManagement"]?.typeName ?? ""] ?? "—")
                LabeledContent("Catch-all", value: domain["catchAllAddress"]?.string ?? "aus")
                LabeledContent("Plus-Adressen", value: domain["subAddressing"]?.typeName == "Disabled" ? "aus" : "erlaubt")
            }
            Section {
                if let zone = domain["dnsZoneFile"]?.string, !zone.isEmpty {
                    Text(zone)
                        .font(.caption2.monospaced())
                        .textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading)
                    Button {
                        UIPasteboard.general.string = zone
                        copied = "DNS-Einträge kopiert"
                    } label: { Label("Kopieren", systemImage: "doc.on.doc") }
                    ShareLink(item: zone) { Label("Teilen", systemImage: "square.and.arrow.up") }
                } else {
                    Text("Stalwart liefert für diese Domain keine Zonendaten.").foregroundStyle(.secondary)
                }
            } header: {
                Text("DNS-Einträge")
            } footer: {
                Text("Diese Einträge erwartet Stalwart, z. B. für deSEC.")
            }
        }
        .scrollContentBackground(.hidden)
        .navigationTitle(domain["name"]?.string ?? "Domain")
        .banner($copied)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) { Button("Bearbeiten") { editing = true } }
        }
        .sheet(isPresented: $editing) {
            NavigationStack { DomainEditor(domain: domain, onSaved: onSaved) }
        }
    }
}

struct DomainEditor: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    let domain: JSONValue?
    let onSaved: () -> Void

    @State private var name = ""
    @State private var enable = true
    @State private var description = ""
    @State private var aliases: [String] = []
    @State private var newAlias = ""
    @State private var catchAll = ""
    @State private var subAddressing = "Enabled"
    @State private var relay = false
    @State private var report = "mailto:postmaster"
    @State private var error: String?
    @State private var confirmDelete = false

    var body: some View {
        Form {
            if let error { ErrorBanner(text: error).listRowBackground(Color.clear) }
            Section {
                TextField("klemenz.me", text: $name).textInputAutocapitalization(.never).autocorrectionDisabled().disabled(domain != nil)
                Toggle("Aktiv", isOn: $enable)
                TextField("Beschreibung", text: $description)
            }
            Section("Alias-Domains") {
                ForEach(aliases, id: \.self) { Text($0) }.onDelete { aliases.remove(atOffsets: $0) }
                HStack {
                    TextField("andere-domain.de", text: $newAlias).textInputAutocapitalization(.never).autocorrectionDisabled()
                    Button("Hinzufügen") {
                        let v = newAlias.trimmingCharacters(in: .whitespaces).lowercased()
                        if !v.isEmpty, !aliases.contains(v) { aliases.append(v) }
                        newAlias = ""
                    }
                    .disabled(newAlias.isEmpty)
                }
            }
            Section {
                TextField("Catch-all-Adresse (leer = abweisen)", text: $catchAll)
                    .textInputAutocapitalization(.never).keyboardType(.emailAddress).autocorrectionDisabled()
                if subAddressing == "Custom" {
                    LabeledContent("Plus-Adressen", value: "Eigene Regel")
                } else {
                    Picker("Plus-Adressen", selection: $subAddressing) {
                        Text("Erlaubt").tag("Enabled"); Text("Aus").tag("Disabled")
                    }
                }
                Toggle("Relay für fremde Empfänger", isOn: $relay)
                TextField("Report-Adresse", text: $report).textInputAutocapitalization(.never).autocorrectionDisabled()
            }
            if domain != nil {
                Section { Button("Domain löschen", role: .destructive) { confirmDelete = true } }
            }
        }
        .navigationTitle(domain?["name"]?.string ?? "Neue Domain")
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            ToolbarItem(placement: .cancellationAction) { Button("Abbrechen") { dismiss() } }
            ToolbarItem(placement: .confirmationAction) { Button("Sichern") { Task { await save() } } }
        }
        .confirmationDialog("Domain samt Konten löschen?", isPresented: $confirmDelete, titleVisibility: .visible) {
            Button("Löschen", role: .destructive) { Task { await remove() } }
        }
        .onAppear {
            guard let d = domain else { return }
            name = d["name"]?.string ?? ""
            enable = d["enable"]?.bool ?? true
            description = d["description"]?.string ?? ""
            aliases = d["aliases"]?.setKeys ?? []
            catchAll = d["catchAllAddress"]?.string ?? ""
            subAddressing = d["subAddressing"]?.typeName ?? "Enabled"
            relay = d["allowRelaying"]?.bool ?? false
            report = d["reportAddressUri"]?.string ?? ""
        }
    }

    private func save() async {
        var v: [String: JSONValue] = [
            "enable": .bool(enable),
            "description": description.isEmpty ? .null : .string(description),
            "aliases": .set(aliases),
            "catchAllAddress": catchAll.isEmpty ? .null : .string(catchAll),
            "allowRelaying": .bool(relay),
            "reportAddressUri": report.isEmpty ? .null : .string(report),
        ]
        if subAddressing != "Custom" { v["subAddressing"] = .variant(subAddressing) }
        do {
            if let id = domain?["id"]?.string {
                try await state.api.set("Domain", update: [id: .object(v)])
            } else {
                guard !name.isEmpty else { throw APIError(status: 0, message: "Domainname fehlt") }
                v["name"] = .string(name.lowercased())
                v["certificateManagement"] = .variant("Manual")
                v["dnsManagement"] = .variant("Manual")
                try await state.api.set("Domain", create: .object(v))
            }
            onSaved()
            dismiss()
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func remove() async {
        guard let id = domain?["id"]?.string else { return }
        do {
            try await state.api.set("Domain", destroy: [id])
            onSaved()
            dismiss()
        } catch {
            self.error = error.localizedDescription
        }
    }
}
