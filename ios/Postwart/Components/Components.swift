import SwiftUI

/// Glas-Karte als Grundbaustein.
struct GlassCard<Content: View>: View {
    var padding: CGFloat = 16
    @ViewBuilder let content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 12) { content }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(padding)
            .glassEffect(.regular, in: .rect(cornerRadius: 22))
    }
}

struct SectionTitle: View {
    let title: String
    var systemImage: String?
    var trailing: String?

    var body: some View {
        HStack(spacing: 8) {
            if let systemImage { Image(systemName: systemImage).foregroundStyle(Color.pwBlue) }
            Text(title).font(.headline)
            Spacer()
            if let trailing { Text(trailing).font(.caption).foregroundStyle(.secondary) }
        }
    }
}

struct ErrorBanner: View {
    let text: String
    var info = false

    var body: some View {
        Label(text, systemImage: info ? "info.circle" : "exclamationmark.triangle")
            .font(.footnote)
            .foregroundStyle(info ? Color.pwBlue : Color.pwRose)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(12)
            .background((info ? Color.pwBlue : Color.pwRose).opacity(0.12), in: .rect(cornerRadius: 14))
    }
}

struct StatusPill: View {
    let text: String
    let color: Color

    var body: some View {
        HStack(spacing: 5) {
            Circle().fill(color).frame(width: 6, height: 6)
            Text(text).lineLimit(1)
        }
        .font(.caption.weight(.semibold))
        .foregroundStyle(color)
        .padding(.horizontal, 9)
        .padding(.vertical, 4)
        .background(color.opacity(0.14), in: .capsule)
    }
}

struct Chip: View {
    let label: String
    let value: String

    var body: some View {
        HStack(spacing: 4) {
            Text(label).foregroundStyle(.secondary)
            Text(value).lineLimit(1)
        }
        .font(.caption)
        .padding(.horizontal, 8)
        .padding(.vertical, 3)
        .background(.white.opacity(0.06), in: .rect(cornerRadius: 7))
    }
}

/// Einfache Zeilenumbruch-Anordnung für Chips.
struct FlowLayout: Layout {
    var spacing: CGFloat = 6

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let width = proposal.width ?? 320
        var x: CGFloat = 0, y: CGFloat = 0, row: CGFloat = 0
        for v in subviews {
            let s = v.sizeThatFits(.init(width: width, height: nil))
            if x + s.width > width, x > 0 {
                x = 0
                y += row + spacing
                row = 0
            }
            x += s.width + spacing
            row = max(row, s.height)
        }
        return CGSize(width: width, height: y + row)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        var x = bounds.minX, y = bounds.minY, row: CGFloat = 0
        for v in subviews {
            let s = v.sizeThatFits(.init(width: bounds.width, height: nil))
            if x + s.width > bounds.maxX, x > bounds.minX {
                x = bounds.minX
                y += row + spacing
                row = 0
            }
            v.place(at: CGPoint(x: x, y: y), proposal: .init(s))
            x += s.width + spacing
            row = max(row, s.height)
        }
    }
}

struct FieldChips: View {
    let event: Event
    var max = 99
    var skip: Set<String> = []

    var body: some View {
        FlowLayout {
            ForEach(Array(EventLabels.fields(event, skip: skip).prefix(max)), id: \.key) { f in
                Chip(label: f.label, value: f.value)
            }
        }
    }
}

struct EventRow: View {
    let event: Event
    var withDate = false

    var body: some View {
        let tone = EventLabels.tone(event.eventType)
        HStack(alignment: .top, spacing: 10) {
            RoundedRectangle(cornerRadius: 2)
                .fill(Palette.tone(tone))
                .frame(width: 3)
            VStack(alignment: .leading, spacing: 6) {
                HStack(spacing: 8) {
                    Text(EventLabels.groupLabel(event.group))
                        .font(.caption2.weight(.bold))
                        .foregroundStyle(Palette.group(event.group))
                        .padding(.horizontal, 6).padding(.vertical, 2)
                        .background(Palette.group(event.group).opacity(0.14), in: .rect(cornerRadius: 5))
                    Text(EventLabels.label(event.eventType)).font(.subheadline.weight(.medium)).lineLimit(1)
                    Spacer()
                    Text(withDate ? Fmt.dateTime(event.date) : Fmt.time(event.date))
                        .font(.caption.monospacedDigit()).foregroundStyle(.secondary)
                }
                FieldChips(event: event, max: 6, skip: ["spanId"])
            }
        }
        .padding(.vertical, 4)
    }
}

/// Lädt Daten und zeigt Laden/Fehler einheitlich an.
struct LoadState<T> {
    var value: T?
    var error: String?
    var loading = false
}

struct LoadingOrError: View {
    let error: String?

    var body: some View {
        if let error {
            ErrorBanner(text: error).padding()
        } else {
            ProgressView().frame(maxWidth: .infinity).padding(40)
        }
    }
}

extension View {
    /// Toast-artige Meldung über die Navigationsleiste.
    func banner(_ text: Binding<String?>, bad: Bool = false) -> some View {
        overlay(alignment: .top) {
            if let t = text.wrappedValue {
                Label(t, systemImage: bad ? "exclamationmark.triangle.fill" : "checkmark.circle.fill")
                    .font(.footnote.weight(.medium))
                    .foregroundStyle(bad ? Color.pwRose : Color.pwGreen)
                    .padding(.horizontal, 14).padding(.vertical, 10)
                    .glassEffect(.regular, in: .capsule)
                    .padding(.top, 6)
                    .transition(.move(edge: .top).combined(with: .opacity))
                    .task {
                        try? await Task.sleep(for: .seconds(bad ? 6 : 3))
                        withAnimation { text.wrappedValue = nil }
                    }
            }
        }
        .animation(.spring, value: text.wrappedValue)
    }
}
