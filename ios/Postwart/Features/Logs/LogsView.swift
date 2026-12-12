import SwiftUI

struct LogsView: View {
    @Environment(AppState.self) private var state
    @State private var events: [Event] = []
    @State private var mode = "live"
    @State private var paused = false
    @State private var groups: Set<String> = []
    @State private var search = ""
    @State private var error: String?
    @State private var seq: UInt64 = 0
    /// Auth-Challenges (401 vor dem Login) sind normal und standardmäßig ausgeblendet.
    @State private var challenges = false

    private let modes = [("live", "Live"), ("1h", "1 Std."), ("24h", "24 Std."), ("7d", "7 Tage"), ("30d", "30 Tage"), ("90d", "90 Tage")]

    private var shown: [Event] {
        guard mode == "live" else { return events }
        let needle = search.lowercased()
        return events.filter { ev in
            (groups.isEmpty || groups.contains(ev.group)) &&
            (needle.isEmpty || (ev["_msg"] ?? "").lowercased().contains(needle) || EventLabels.label(ev.eventType).lowercased().contains(needle))
        }
    }

    var body: some View {
        List {
            Section {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 6) {
                        ForEach(EventLabels.groups, id: \.key) { g in
                            Button {
                                if groups.contains(g.key) { groups.remove(g.key) } else { groups.insert(g.key) }
                            } label: {
                                Text(g.label)
                                    .font(.caption.weight(.semibold))
                                    .padding(.horizontal, 10).padding(.vertical, 5)
                                    .foregroundStyle(Palette.group(g.key))
                                    .background(Palette.group(g.key).opacity(groups.contains(g.key) ? 0.25 : 0.08), in: .capsule)
                                    .overlay(Capsule().stroke(Palette.group(g.key).opacity(groups.contains(g.key) ? 0.8 : 0)))
                            }
                            .buttonStyle(.plain)
                        }
                        Button { challenges.toggle() } label: {
                            Text("Login-Anforderungen")
                                .font(.caption.weight(.semibold))
                                .padding(.horizontal, 10).padding(.vertical, 5)
                                .foregroundStyle(.secondary)
                                .background(Color.secondary.opacity(challenges ? 0.25 : 0.08), in: .capsule)
                                .overlay(Capsule().stroke(Color.secondary.opacity(challenges ? 0.8 : 0)))
                        }
                        .buttonStyle(.plain)
                    }
                }
                .listRowBackground(Color.clear)
                if let error { ErrorBanner(text: error).listRowBackground(Color.clear) }
            }
            Section {
                ForEach(shown, id: \.stableID) { ev in
                    EventRow(event: ev, withDate: mode != "live" && mode != "1h")
                        .listRowBackground(Color.white.opacity(0.03))
                }
                if shown.isEmpty {
                    Text(mode == "live" ? "Warte auf Ereignisse …" : "Keine Ereignisse gefunden.")
                        .foregroundStyle(.secondary).frame(maxWidth: .infinity).listRowBackground(Color.clear)
                }
            }
        }
        .scrollContentBackground(.hidden)
        .navigationTitle("Logs")
        .searchable(text: $search, prompt: "Volltextsuche")
        .toolbar {
            ToolbarItem(placement: .topBarLeading) {
                if mode == "live" {
                    Button { paused.toggle() } label: {
                        Image(systemName: paused ? "play.fill" : "pause.fill")
                    }
                }
            }
            ToolbarItem(placement: .topBarTrailing) {
                Picker("Zeitraum", selection: $mode) { ForEach(modes, id: \.0) { Text($0.1).tag($0.0) } }
                    .pickerStyle(.menu)
            }
        }
        .task(id: "\(mode)|\(challenges)") {
            if mode == "live" { await live() }
        }
        .task(id: "\(mode)|\(search)|\(groups.sorted().joined(separator: ","))|\(challenges)") {
            guard mode != "live" else { return }
            try? await Task.sleep(for: .milliseconds(300))
            guard !Task.isCancelled else { return }
            await history()
        }
    }

    private func live() async {
        seq = 0
        events = []
        while !Task.isCancelled {
            if !paused {
                do {
                    let r: LiveResponse = try await state.api.get("/api/v1/events/live", query: ["since": String(seq), "challenges": challenges ? "1" : "0"])
                    seq = r.seq
                    if !r.events.isEmpty { events = Array((r.events.reversed() + events).prefix(800)) }
                    error = nil
                } catch {
                    self.error = error.localizedDescription
                }
            }
            try? await Task.sleep(for: .seconds(2))
        }
    }

    private func history() async {
        do {
            let r: EventsResponse = try await state.api.get("/api/v1/events", query: [
                "range": mode, "q": search, "groups": groups.sorted().joined(separator: ","), "limit": "500",
                "challenges": challenges ? "1" : "0",
            ])
            events = r.events
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }
}
