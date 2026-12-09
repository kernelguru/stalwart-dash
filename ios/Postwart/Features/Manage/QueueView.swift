import SwiftUI

struct QueueView: View {
    @Environment(AppState.self) private var state
    @State private var messages: [JSONValue]?
    @State private var error: String?
    @State private var toast: String?
    @State private var toastBad = false

    var body: some View {
        List {
            if let error { ErrorBanner(text: error).listRowBackground(Color.clear) }
            if let messages {
                if messages.isEmpty {
                    ContentUnavailableView("Queue ist leer", systemImage: "tray", description: Text("Alles zugestellt."))
                        .listRowBackground(Color.clear)
                }
                ForEach(messages, id: \.self) { m in
                    QueueRow(message: m)
                        .listRowBackground(Color.white.opacity(0.03))
                        .swipeActions(edge: .trailing) {
                            Button(role: .destructive) { Task { await remove(m) } } label: { Label("Verwerfen", systemImage: "trash") }
                        }
                        .swipeActions(edge: .leading) {
                            Button { Task { await retry(m) } } label: { Label("Jetzt zustellen", systemImage: "paperplane") }
                                .tint(.pwBlue)
                        }
                }
            } else if error == nil {
                ProgressView().frame(maxWidth: .infinity).listRowBackground(Color.clear)
            }
        }
        .scrollContentBackground(.hidden)
        .navigationTitle("Queue")
        .banner($toast, bad: toastBad)
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Menu {
                    Button { Task { await action("PauseMtaQueue", "Queue pausiert") } } label: { Label("Queue pausieren", systemImage: "pause") }
                    Button { Task { await action("ResumeMtaQueue", "Queue läuft wieder") } } label: { Label("Queue fortsetzen", systemImage: "play") }
                } label: { Image(systemName: "ellipsis.circle") }
            }
        }
        .task {
            while !Task.isCancelled {
                await load()
                try? await Task.sleep(for: .seconds(15))
            }
        }
        .refreshable { await load() }
    }

    private func load() async {
        do {
            let list = try await state.api.list("QueuedMessage")
            messages = list.sorted { ($0["createdAt"]?.string ?? "") > ($1["createdAt"]?.string ?? "") }
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func retry(_ m: JSONValue) async {
        guard let id = m["id"]?.string else { return }
        let now = ISO8601DateFormatter().string(from: Date())
        await run("Zustellung neu angestoßen") {
            try await state.api.set("QueuedMessage", update: [id: .object(["nextRetry": .string(now)])])
        }
    }

    private func remove(_ m: JSONValue) async {
        guard let id = m["id"]?.string else { return }
        await run("Nachricht verworfen") { try await state.api.set("QueuedMessage", destroy: [id]) }
    }

    private func action(_ type: String, _ ok: String) async {
        await run(ok) { try await state.api.action(type) }
    }

    private func run(_ ok: String, _ fn: () async throws -> Void) async {
        do {
            try await fn()
            toastBad = false
            toast = ok
            await load()
        } catch {
            toastBad = true
            toast = error.localizedDescription
        }
    }
}

private struct QueueRow: View {
    let message: JSONValue

    private let statusText = ["Scheduled": "Geplant", "Completed": "Zugestellt", "TemporaryFailure": "Vorübergehender Fehler", "PermanentFailure": "Fehlgeschlagen"]
    private func statusColor(_ s: String) -> Color {
        switch s {
        case "Completed": return .pwGreen
        case "TemporaryFailure": return .pwOrange
        case "PermanentFailure": return .pwRose
        default: return .pwBlue
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text(message["returnPath"]?.string ?? "<> Zustellbericht").font(.subheadline.weight(.semibold)).lineLimit(1)
                Spacer()
                if let size = message["size"]?.double { Text(Fmt.bytes(size)).font(.caption).foregroundStyle(.secondary) }
            }
            if let next = message["nextRetry"]?.string, let d = ISO8601DateFormatter().date(from: next) {
                Text("Nächster Versuch \(Fmt.relative(d))").font(.caption).foregroundStyle(.secondary)
            }
            ForEach(Array((message["recipients"]?.object ?? [:]).sorted { $0.key < $1.key }), id: \.key) { addr, r in
                let st = r["status"]?.typeName ?? "Scheduled"
                VStack(alignment: .leading, spacing: 3) {
                    HStack {
                        Image(systemName: "arrow.right").font(.caption2).foregroundStyle(.secondary)
                        Text(addr).font(.caption).lineLimit(1)
                        Spacer()
                        StatusPill(text: statusText[st] ?? st, color: statusColor(st))
                    }
                    if let err = r["status"]?["errorMessage"]?.string ?? r["status"]?["responseMessage"]?.string {
                        Text(err).font(.caption2).foregroundStyle(st == "Completed" ? Color.secondary : Color.pwRose).lineLimit(3)
                    }
                    if let n = r["retryCount"]?.double, n > 0 {
                        Text("\(Int(n)) Versuch(e)").font(.caption2).foregroundStyle(.tertiary)
                    }
                }
                .padding(8)
                .background(.white.opacity(0.04), in: .rect(cornerRadius: 10))
            }
        }
        .padding(.vertical, 4)
    }
}
