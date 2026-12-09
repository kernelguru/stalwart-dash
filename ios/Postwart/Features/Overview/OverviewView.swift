import SwiftUI
import Charts

struct OverviewView: View {
    @Environment(AppState.self) private var state
    @State private var overview: Overview?
    @State private var chart: Timeseries?
    @State private var range = "24h"
    @State private var hidden: Set<String> = []
    @State private var error: String?

    private let ranges = [("24h", "24 Std."), ("7d", "7 Tage"), ("30d", "30 Tage"), ("90d", "90 Tage")]
    private let icons = ["received": "tray.and.arrow.down", "spam": "exclamationmark.shield",
                         "rejected": "xmark.octagon", "delivered": "paperplane", "failed": "exclamationmark.triangle"]
    private static let badUp: Set<String> = ["spam", "rejected", "failed", "authFailed", "ipBlocked", "bans", "unauthorized", "rateLimit"]

    var body: some View {
        ScrollView {
            VStack(spacing: 16) {
                if let error { ErrorBanner(text: error) }
                if let o = overview {
                    if o.scrapeUp == false {
                        ErrorBanner(text: "VictoriaMetrics erreicht den Prometheus-Endpoint von Stalwart nicht.")
                    }
                    kpis(o)
                    chartCard
                    liveCard(o)
                    securityCard(o)
                    authCard(o)
                } else if error == nil {
                    ProgressView().padding(60)
                }
            }
            .padding(16)
        }
        .navigationTitle("Übersicht")
        .refreshable { await load() }
        .task {
            while !Task.isCancelled {
                await load()
                try? await Task.sleep(for: .seconds(30))
            }
        }
        .task(id: range) { await loadChart() }
    }

    // MARK: Laden

    private func load() async {
        do {
            overview = try await state.api.get("/api/v1/overview")
            error = nil
            if range == "24h" { await loadChart() }
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func loadChart() async {
        do { chart = try await state.api.get("/api/v1/timeseries", query: ["range": range]) } catch { self.error = error.localizedDescription }
    }

    // MARK: Bausteine

    private func kpis(_ o: Overview) -> some View {
        LazyVGrid(columns: [GridItem(.flexible(), spacing: 12), GridItem(.flexible(), spacing: 12)], spacing: 12) {
            ForEach(o.traffic) { c in
                VStack(alignment: .leading, spacing: 8) {
                    HStack {
                        Image(systemName: icons[c.key] ?? "circle")
                            .foregroundStyle(Palette.series(c.key))
                            .frame(width: 28, height: 28)
                            .background(Palette.series(c.key).opacity(0.15), in: .rect(cornerRadius: 9))
                        Spacer()
                        TrendBadge(card: c, badWhenUp: Self.badUp.contains(c.key))
                    }
                    Text(Fmt.num(c.value)).font(.title.bold().monospacedDigit())
                    Text(c.label).font(.caption).foregroundStyle(.secondary).lineLimit(1)
                }
                .padding(14)
                .frame(maxWidth: .infinity, alignment: .leading)
                .glassEffect(.regular.tint(Palette.series(c.key).opacity(0.08)), in: .rect(cornerRadius: 20))
            }
        }
    }

    private var chartCard: some View {
        GlassCard {
            SectionTitle(title: "Mailverkehr", systemImage: "chart.xyaxis.line")
            Picker("Zeitraum", selection: $range) {
                ForEach(ranges, id: \.0) { Text($0.1).tag($0.0) }
            }
            .pickerStyle(.segmented)

            if let chart {
                let visible = chart.series.filter { !hidden.contains($0.key) }
                Chart {
                    ForEach(visible) { s in
                        ForEach(s.points, id: \.t) { p in
                            AreaMark(x: .value("Zeit", p.date), y: .value("Anzahl", p.v), stacking: .unstacked)
                                .foregroundStyle(by: .value("Serie", s.label))
                                .interpolationMethod(.monotone)
                                .opacity(0.18)
                            LineMark(x: .value("Zeit", p.date), y: .value("Anzahl", p.v))
                                .foregroundStyle(by: .value("Serie", s.label))
                                .interpolationMethod(.monotone)
                                .lineStyle(StrokeStyle(lineWidth: 2))
                        }
                    }
                }
                .chartForegroundStyleScale(domain: chart.series.map(\.label), range: chart.series.map { Palette.series($0.key) })
                .chartLegend(.hidden)
                .frame(height: 220)

                FlowLayout {
                    ForEach(chart.series) { s in
                        Button {
                            if hidden.contains(s.key) { hidden.remove(s.key) } else { hidden.insert(s.key) }
                        } label: {
                            HStack(spacing: 6) {
                                RoundedRectangle(cornerRadius: 3).fill(Palette.series(s.key)).frame(width: 10, height: 10)
                                Text(s.label).font(.caption)
                                Text(Fmt.num(s.points.reduce(0) { $0 + $1.v })).font(.caption.bold())
                            }
                            .padding(.horizontal, 9).padding(.vertical, 5)
                            .background(.white.opacity(0.05), in: .rect(cornerRadius: 9))
                            .opacity(hidden.contains(s.key) ? 0.4 : 1)
                        }
                        .buttonStyle(.plain)
                    }
                }
            } else {
                ProgressView().frame(height: 220).frame(maxWidth: .infinity)
            }
        }
    }

    private func liveCard(_ o: Overview) -> some View {
        GlassCard {
            SectionTitle(title: "Server live", systemImage: "waveform.path.ecg")
            LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 10) {
                ForEach(o.live) { c in
                    VStack(alignment: .leading, spacing: 2) {
                        Text(c.label).font(.caption).foregroundStyle(.secondary)
                        Text(Fmt.card(c)).font(.title3.bold().monospacedDigit())
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(10)
                    .background(.white.opacity(0.04), in: .rect(cornerRadius: 12))
                }
            }
        }
    }

    private func securityCard(_ o: Overview) -> some View {
        GlassCard {
            SectionTitle(title: "Sicherheit", systemImage: "shield.lefthalf.filled", trailing: "24 Std.")
            ForEach(o.security) { c in
                HStack {
                    Text(c.label).foregroundStyle(.secondary)
                    Spacer()
                    Text(Fmt.num(c.value)).bold().monospacedDigit()
                    TrendBadge(card: c, badWhenUp: Self.badUp.contains(c.key))
                }
                .font(.subheadline)
            }
        }
    }

    private func authCard(_ o: Overview) -> some View {
        let a = Dictionary(uniqueKeysWithValues: o.mailAuth.map { ($0.key, $0.value) })
        return GlassCard {
            SectionTitle(title: "Absender-Prüfung", systemImage: "checkmark.seal", trailing: "24 Std.")
            RatioRow(label: "DMARC", pass: a["dmarcPass"] ?? 0, fail: a["dmarcFail"] ?? 0)
            RatioRow(label: "DKIM", pass: a["dkimPass"] ?? 0, fail: a["dkimFail"] ?? 0)
            RatioRow(label: "SPF", pass: a["spfPass"] ?? 0, fail: a["spfFail"] ?? 0)
        }
    }
}

struct TrendBadge: View {
    let card: Card
    let badWhenUp: Bool

    var body: some View {
        if let t = card.trend {
            if abs(t) < 0.5 {
                Text("±0 %").font(.caption2).foregroundStyle(.secondary)
            } else {
                let up = t > 0
                let bad = badWhenUp ? up : !up
                Label("\(Int(abs(t).rounded())) %", systemImage: up ? "arrow.up.right" : "arrow.down.right")
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(bad ? Color.pwRose : Color.pwGreen)
                    .padding(.horizontal, 6).padding(.vertical, 2)
                    .background((bad ? Color.pwRose : Color.pwGreen).opacity(0.12), in: .capsule)
            }
        }
    }
}

struct RatioRow: View {
    let label: String
    let pass: Double
    let fail: Double

    var body: some View {
        let total = pass + fail
        let pct = total > 0 ? pass / total : 0
        VStack(alignment: .leading, spacing: 5) {
            HStack {
                Text(label).foregroundStyle(.secondary)
                Spacer()
                Text(total > 0 ? "\(Int((pct * 100).rounded())) %" : "—").bold()
            }
            .font(.subheadline)
            GeometryReader { g in
                HStack(spacing: 0) {
                    Rectangle().fill(Color.pwGreen).frame(width: g.size.width * pct)
                    Rectangle().fill(total > 0 ? Color.pwRose : Color.white.opacity(0.06))
                }
            }
            .frame(height: 7)
            .clipShape(.capsule)
            HStack {
                Text("\(Fmt.num(pass)) bestanden")
                Spacer()
                Text("\(Fmt.num(fail)) fehlgeschlagen")
            }
            .font(.caption2).foregroundStyle(.secondary)
        }
    }
}
