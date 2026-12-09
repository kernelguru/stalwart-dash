import SwiftUI

@main
struct PostwartApp: App {
    @State private var state = AppState()
    @Environment(\.scenePhase) private var scenePhase

    var body: some Scene {
        WindowGroup {
            RootView()
                .environment(state)
                .tint(.pwBlue)
                .preferredColorScheme(.dark)
                .task { await state.start() }
                .onChange(of: scenePhase) { _, phase in
                    if phase == .background { state.lockIfNeeded() }
                }
        }
    }
}

struct RootView: View {
    @Environment(AppState.self) private var state

    var body: some View {
        ZStack {
            Background()
            switch state.phase {
            case .starting:
                ProgressView()
            case .loggedOut:
                LoginView()
            case .ready:
                MainTabs()
                    .blur(radius: state.locked ? 24 : 0)
                    .allowsHitTesting(!state.locked)
                if state.locked { LockView() }
            }
        }
    }
}

struct MainTabs: View {
    var body: some View {
        TabView {
            Tab("Übersicht", systemImage: "square.grid.2x2") {
                NavigationStack { OverviewView() }
            }
            Tab("Mails", systemImage: "envelope.badge") {
                NavigationStack { MailsView() }
            }
            Tab("Logs", systemImage: "list.bullet.rectangle") {
                NavigationStack { LogsView() }
            }
            Tab("Verwalten", systemImage: "slider.horizontal.3") {
                NavigationStack { ManageView() }
            }
        }
        .tabBarMinimizeBehavior(.onScrollDown)
    }
}

struct LockView: View {
    @Environment(AppState.self) private var state

    var body: some View {
        VStack(spacing: 20) {
            Image(systemName: "lock.shield")
                .font(.system(size: 56, weight: .semibold))
                .foregroundStyle(LinearGradient(colors: [.pwBlue, .pwViolet], startPoint: .topLeading, endPoint: .bottomTrailing))
            Text("Postwart ist gesperrt").font(.title3.bold())
            Button {
                Task { await state.unlock() }
            } label: {
                Label("Entsperren", systemImage: "faceid").padding(.horizontal, 8)
            }
            .buttonStyle(.glassProminent)
        }
        .task { await state.unlock() }
    }
}

/// Dunkler Hintergrund mit farbigem Schimmer, wie in der Web-GUI.
struct Background: View {
    var body: some View {
        ZStack {
            Color(hex: 0x070B14)
            RadialGradient(colors: [Color.pwBlue.opacity(0.22), .clear], center: .topLeading, startRadius: 10, endRadius: 420)
            RadialGradient(colors: [Color.pwViolet.opacity(0.18), .clear], center: .trailing, startRadius: 10, endRadius: 460)
            RadialGradient(colors: [Color.pwGreen.opacity(0.10), .clear], center: .bottom, startRadius: 10, endRadius: 420)
        }
        .ignoresSafeArea()
    }
}
