import SwiftUI

struct SecurityView: View {
    @Environment(AppState.self) private var state
    @State private var report: SecurityReport?
    @State private var range = "24h"
    @State private var error: String?

    var body: some View {
        ScrollView {
            VStack(spacing: 16) {
                Picker("Zeitraum", selection: $range) {
                    Text("24 Std.").tag("24h"); Text("7 Tage").tag("7d"); Text("30 Tage").tag("30d"); Text("90 Tage").tag("90d")
                }
                .pickerStyle(.segmented)
                if let error { ErrorBanner(text: error) }
                if let r = report {
                    ranking("Auffällige IPs", "network.badge.shield.half.filled", r.topIps, .pwRose, empty: "Keine Auffälligkeiten")
                    ranking("Fehl-Logins nach Konto", "person.crop.circle.badge.xmark", r.topAccounts, .pwAmber, empty: "Keine fehlgeschlagenen Logins")
                    ranking("Domains mit SPF/DKIM/DMARC-Fehlern", "globe", r.failedDomains, .pwViolet, empty: "Keine Fehler")
                    GlassCard {
                        SectionTitle(title: "Sperren", systemImage: "hand.raised")
                        if r.bans.isEmpty {
                            Text("Keine Sperren im Zeitraum.").foregroundStyle(.secondary).font(.subheadline)
                        }
                        ForEach(r.bans, id: \.stableID) { EventRow(event: $0, withDate: true) }
                    }
                } else if error == nil {
                    ProgressView().padding(40)
                }
            }
            .padding(16)
        }
        .navigationTitle("Sicherheit")
        .task(id: range) { await load() }
        .refreshable { await load() }
    }

    private func load() async {
        do {
            report = try await state.api.get("/api/v1/security", query: ["range": range])
            error = nil
        } catch {
            self.error = error.localizedDescription
        }
    }

    private func ranking(_ title: String, _ icon: String, _ items: [CountItem], _ color: Color, empty: String) -> some View {
        let maxV = Double(items.map(\.count).max() ?? 1)
        return GlassCard {
            SectionTitle(title: title, systemImage: icon)
            if items.isEmpty { Text(empty).foregroundStyle(.secondary).font(.subheadline) }
            ForEach(items) { i in
                ZStack(alignment: .leading) {
                    GeometryReader { g in
                        RoundedRectangle(cornerRadius: 9)
                            .fill(color.opacity(0.18))
                            .frame(width: max(8, g.size.width * Double(i.count) / maxV))
                    }
                    HStack {
                        Text(i.key).font(.subheadline.monospaced()).lineLimit(1).textSelection(.enabled)
                        if let proxy = i.proxy {
                            Text("über \(proxy)").font(.caption).foregroundStyle(.secondary)
                        }
                        Spacer()
                        Text("\(i.count)").bold().monospacedDigit()
                    }
                    .padding(.horizontal, 10)
                }
                .frame(height: 34)
            }
        }
    }
}
