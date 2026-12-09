import SwiftUI

enum Fmt {
    static let number: NumberFormatter = {
        let f = NumberFormatter()
        f.locale = Locale(identifier: "de_DE")
        f.numberStyle = .decimal
        f.maximumFractionDigits = 0
        return f
    }()

    static func num(_ v: Double) -> String { number.string(from: NSNumber(value: v.rounded())) ?? "0" }

    static func bytes(_ v: Double) -> String {
        ByteCountFormatter.string(fromByteCount: Int64(v), countStyle: .binary)
    }

    static func card(_ c: Card) -> String {
        guard c.present else { return "—" }
        return c.unit == "bytes" ? bytes(c.value) : num(c.value)
    }

    static func time(_ d: Date) -> String { d.formatted(.dateTime.hour().minute().second()) }
    static func dateTime(_ d: Date) -> String { d.formatted(.dateTime.day().month(.twoDigits).hour().minute()) }
    static func relative(_ d: Date) -> String { d.formatted(.relative(presentation: .named)) }
}

extension Color {
    init(hex: UInt32) {
        self.init(.sRGB,
                  red: Double((hex >> 16) & 0xFF) / 255,
                  green: Double((hex >> 8) & 0xFF) / 255,
                  blue: Double(hex & 0xFF) / 255)
    }

    static let pwBlue = Color(hex: 0x38BDF8)
    static let pwViolet = Color(hex: 0xA78BFA)
    static let pwGreen = Color(hex: 0x34D399)
    static let pwAmber = Color(hex: 0xFBBF24)
    static let pwRose = Color(hex: 0xFB7185)
    static let pwOrange = Color(hex: 0xFB923C)
}

enum Palette {
    static func series(_ key: String) -> Color {
        switch key {
        case "received": return .pwBlue
        case "spam": return .pwAmber
        case "rejected": return .pwRose
        case "delivered": return .pwGreen
        case "failed": return .pwViolet
        default: return .secondary
        }
    }

    static func status(_ s: String) -> Color {
        switch s {
        case "delivered", "inbox": return .pwGreen
        case "spam": return .pwAmber
        case "rejected", "bounced": return .pwRose
        case "deferred": return .pwOrange
        default: return .pwBlue
        }
    }

    static func tone(_ t: EventTone) -> Color {
        switch t {
        case .ok: return .pwGreen
        case .bad: return .pwRose
        case .warn: return .pwAmber
        case .info: return .pwBlue
        case .muted: return .secondary
        }
    }

    static func group(_ g: String) -> Color {
        switch g {
        case "smtp": return .pwBlue
        case "queue": return .pwViolet
        case "delivery": return .pwGreen
        case "message-ingest": return Color(hex: 0x2DD4BF)
        case "spam": return .pwAmber
        case "auth": return Color(hex: 0xF472B6)
        case "security": return .pwRose
        default: return .secondary
        }
    }
}
