import SwiftUI

struct MailsView: View {
    @Environment(AppState.self) private var state
    @State private var mails: [Mail] = []
    @State private var hasMore = false
    @State private var next: Date?
    @State private var range = "24h"
    @State private var direction = ""
    @State private var status = ""
    @State private var search = ""
    @State private var error: String?
    @State private var loading = false

    private let ranges = [("24h", "24 Std."), ("7d", "7 Tage"), ("30d", "30 Tage"), ("90d", "90 Tage")]
    private let directions = [("", "Alle"), ("in", "Eingehend"), ("out", "Ausgehend"), ("system", "System")]
    private let statuses = [("", "Alle"), ("delivered", "Zugestellt"), ("spam", "Spam"), ("rejected", "Abgewiesen"),
                            ("failed", "Unzustellbar"), ("deferred", "Verzögert"), ("queued", "Wartend")]

    var body: some View {
        List {
            if let error { ErrorBanner(text: error).listRowBackground(Color.clear) }
            ForEach(mails) { m in
                NavigationLink(value: m) { MailRow(mail: m) }
                    .listRowBackground(Color.white.opacity(0.03))
            }
            if hasMore {
                Button("Ältere laden") { Task { await load(more: true) } }
                    .frame(maxWidth: .infinity)
                    .listRowBackground(Color.clear)
            }
            if !loading && mails.isEmpty && error == nil {
                ContentUnavailableView("Keine Mails", systemImage: "tray", description: Text("Im gewählten Zeitraum ist nichts angekommen oder rausgegangen."))
                    .listRowBackground(Color.clear)
            }
        }
        .scrollContentBackground(.hidden)
        .overlay { if loading && mails.isEmpty { ProgressView() } }
        .navigationTitle("Mail-Verlauf")
        .navigationDestination(for: Mail.self) { MailDetailView(mail: $0) }
        .searchable(text: $search, prompt: "Absender, Empfänger, IP …")
        .toolbar {
            ToolbarItem(placement: .topBarTrailing) {
                Menu {
                    Picker("Zeitraum", selection: $range) { ForEach(ranges, id: \.0) { Text($0.1).tag($0.0) } }
                    Picker("Richtung", selection: $direction) { ForEach(directions, id: \.0) { Text($0.1).tag($0.0) } }
                    Picker("Status", selection: $status) { ForEach(statuses, id: \.0) { Text($0.1).tag($0.0) } }
                } label: {
                    Image(systemName: direction.isEmpty && status.isEmpty ? "line.3.horizontal.decrease.circle" : "line.3.horizontal.decrease.circle.fill")
                }
            }
        }
        .refreshable { await load(more: false) }
        .task(id: "\(range)|\(direction)|\(status)|\(search)") {
            try? await Task.sleep(for: .milliseconds(search.isEmpty ? 0 : 350))
            guard !Task.isCancelled else { return }
            await load(more: false)
        }
    }

    private func load(more: Bool) async {
        loading = true
        defer { loading = false }
        var q = ["range": range, "direction": direction, "status": status, "q": search, "limit": "100"]
        if more, let next { q["before"] = ISO8601DateFormatter().string(from: next) }
        do {
            let page: MailPage = try await state.api.get("/api/v1/mails", query: q)
            mails = more ? mails + page.mails : page.mails
            hasMore = page.hasMore
            next = page.next
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }
}

struct MailRow: View {
    let mail: Mail

    var icon: String {
        switch mail.direction {
        case "out": return "arrow.up.right"
        case "system": return "gearshape"
        default: return "arrow.down.left"
        }
    }

    var body: some View {
        HStack(spacing: 12) {
            Image(systemName: icon)
                .font(.footnote.bold())
                .foregroundStyle(mail.direction == "out" ? Color.pwGreen : mail.direction == "system" ? Color.pwViolet : Color.pwBlue)
                .frame(width: 30, height: 30)
                .background(.white.opacity(0.06), in: .rect(cornerRadius: 9))
            VStack(alignment: .leading, spacing: 3) {
                HStack {
                    Text(mail.from.isEmpty ? "—" : mail.from).font(.subheadline.weight(.semibold)).lineLimit(1)
                    Spacer(minLength: 6)
                    StatusPill(text: mail.statusText, color: Palette.status(mail.status))
                }
                Text("an \(mail.to.isEmpty ? "—" : mail.to)").font(.caption).foregroundStyle(.secondary).lineLimit(1)
                HStack {
                    Text(Fmt.dateTime(mail.time))
                    if let d = mail.detail ?? mail.remoteIp, !d.isEmpty { Text("· \(d)").lineLimit(1) }
                }
                .font(.caption2).foregroundStyle(.tertiary)
            }
        }
        .padding(.vertical, 2)
    }
}

struct MailDetailView: View {
    @Environment(AppState.self) private var state
    let mail: Mail
    @State private var events: [Event]?
    @State private var error: String?
    @State private var raw = false

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                GlassCard {
                    Text(mail.from.isEmpty ? "(kein Absender)" : mail.from).font(.title3.bold()).textSelection(.enabled)
                    Text("an \(mail.to)").foregroundStyle(.secondary).textSelection(.enabled)
                    StatusPill(text: mail.statusText, color: Palette.status(mail.status))
                    VStack(spacing: 8) {
                        info("Zeit", Fmt.dateTime(mail.time))
                        if let d = mail.detail, !d.isEmpty { info("Info", d) }
                        if let ip = mail.remoteIp, !ip.isEmpty { info("Absender-IP", ip) }
                        if let h = mail.helo, !h.isEmpty { info("HELO", h) }
                        if let s = mail.size, let n = Double(s) { info("Größe", Fmt.bytes(n)) }
                        if let q = mail.queueId { info("Queue-ID", q) }
                    }
                }

                HStack {
                    Text("Ablauf").font(.headline)
                    Spacer()
                    Toggle("Rohdaten", isOn: $raw).toggleStyle(.button).font(.caption)
                }

                if let error { ErrorBanner(text: error) }
                if let events {
                    if raw {
                        Text(rawJSON(events))
                            .font(.caption2.monospaced())
                            .textSelection(.enabled)
                            .padding(12)
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .background(.black.opacity(0.35), in: .rect(cornerRadius: 12))
                    } else {
                        VStack(alignment: .leading, spacing: 0) {
                            ForEach(Array(events.enumerated()), id: \.offset) { i, ev in
                                TimelineRow(event: ev, last: i == events.count - 1)
                            }
                        }
                    }
                } else if error == nil {
                    ProgressView().frame(maxWidth: .infinity).padding()
                }
            }
            .padding(16)
        }
        .navigationTitle("Mail")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            var q = ["t": ISO8601DateFormatter().string(from: mail.time)]
            if let id = mail.queueId { q["queueId"] = id }
            if let id = mail.spanId { q["spanId"] = id }
            do {
                let r: EventsResponse = try await state.api.get("/api/v1/mails/detail", query: q)
                events = r.events
            } catch {
                self.error = error.localizedDescription
            }
        }
    }

    private func info(_ k: String, _ v: String) -> some View {
        HStack(alignment: .top) {
            Text(k).foregroundStyle(.secondary)
            Spacer()
            Text(v).multilineTextAlignment(.trailing).textSelection(.enabled)
        }
        .font(.subheadline)
    }

    private func rawJSON(_ evs: [Event]) -> String {
        let enc = JSONEncoder()
        enc.outputFormatting = [.prettyPrinted, .sortedKeys]
        return (try? String(data: enc.encode(evs), encoding: .utf8)) ?? ""
    }
}

struct TimelineRow: View {
    let event: Event
    let last: Bool

    var body: some View {
        let color = Palette.tone(EventLabels.tone(event.eventType))
        HStack(alignment: .top, spacing: 12) {
            VStack(spacing: 0) {
                Circle().fill(color).frame(width: 12, height: 12).padding(.top, 4)
                if !last { Rectangle().fill(.white.opacity(0.15)).frame(width: 2) }
            }
            .frame(width: 12)
            VStack(alignment: .leading, spacing: 6) {
                HStack {
                    Text(EventLabels.label(event.eventType)).font(.subheadline.weight(.semibold))
                    Spacer()
                    Text(Fmt.time(event.date)).font(.caption.monospacedDigit()).foregroundStyle(.secondary)
                }
                FieldChips(event: event)
            }
            .padding(.bottom, 14)
        }
    }
}
