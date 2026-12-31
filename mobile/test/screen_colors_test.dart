import 'dart:io';

import 'package:bcrypt/bcrypt.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:securepatrol/core/auth/auth_provider.dart';
import 'package:securepatrol/core/auth/pairing.dart';
import 'package:securepatrol/core/database/sync_service.dart';
import 'package:securepatrol/core/services/push_service.dart';
import 'package:securepatrol/features/attendance/clock_in_screen.dart';
import 'package:securepatrol/features/device/device_info_screen.dart';
import 'package:securepatrol/features/home/home_screen.dart';
import 'package:securepatrol/features/incident/defect_screen.dart';
import 'package:securepatrol/features/incident/incident_screen.dart';
import 'package:securepatrol/features/incident/visitors_screen.dart';
import 'package:securepatrol/features/setup/pending_screen.dart';
import 'package:securepatrol/features/setup/setup_screen.dart';
import 'package:securepatrol/features/sos/sos_alerts_screen.dart';
import 'package:securepatrol/features/sync/outbox_screen.dart';
import 'package:securepatrol/shared/models/models.dart';
import 'package:securepatrol/shared/widgets/ui.dart';
import 'package:securepatrol/theme/app_icons.dart';
import 'package:securepatrol/theme/app_theme.dart';

import 'support/harness.dart';
import 'theme_test.dart' show contrast;

class _PushIn extends PushService {
  _PushIn(this.state, DeviceSession session) : super(session: session, config: const PushConfig(), flags: MemoryPushFlagStore());

  @override
  final PushState state;
}

/// TAQ-63: the setup and report screens follow the system theme. TAQ-42: so do
/// clock-in, outbox, SOS alerts and tablet info, on Graphite.
void main() {
  test('setup, report and dialog code uses theme tokens, not fixed colours', () {
    // AppColors and BukuColors.light never change with the theme; a literal or
    // Material colour cannot either. For an always-dark panel use
    // BukuColors.dark.
    final fixed = RegExp(r'AppColors|BukuColors\.light|Color\(0x|Color\.from|\bColors\.(?!transparent\b)');
    // Deliberate uses, matched as whole lines. A stale entry fails too.
    final allowed = <String>[
      // statusTone maps the constants other screens still pass.
      'if (legacy == AppColors.ok || legacy == c.ok) return (fg: c.ok, bg: c.okBg);',
      'if (legacy == AppColors.warn || legacy == c.warn) return (fg: c.warn, bg: c.warnBg);',
      'if (legacy == AppColors.overdue || legacy == c.overdue) return (fg: c.overdue, bg: c.overdueBg);',
      'if (legacy == AppColors.danger || legacy == AppColors.sos || legacy == c.danger) return (fg: c.danger, bg: c.dangerBg);',
      // Over a photo, not over the theme.
      'color: has ? Colors.black : c.paper,',
      'color: Colors.black54,',
      'child: const Padding(padding: EdgeInsets.all(4), child: Icon(AppIcons.x, size: 16, color: Colors.white))),',
      // The brand panel is ink in both themes.
      'Widget build(BuildContext context) => ColoredBox(color: BukuColors.light.action, child: child);',
    ];
    final files = [
      for (final dir in ['lib/features/setup', 'lib/features/incident', 'lib/features/auth', 'lib/shared/widgets'])
        ...Directory(dir).listSync(recursive: true).whereType<File>(),
      File('lib/features/device/sign_out.dart'),
      File('lib/features/attendance/clock_in_screen.dart'),
      File('lib/features/sync/outbox_screen.dart'),
      File('lib/features/sos/sos_alerts_screen.dart'),
      File('lib/features/device/device_info_screen.dart'),
    ];
    final hits = <String>[];
    final used = <String>{};
    for (final f in files) {
      final lines = f.readAsLinesSync();
      for (var i = 0; i < lines.length; i++) {
        final line = lines[i].trim();
        if (line.startsWith('//') || !fixed.hasMatch(line)) continue;
        if (allowed.contains(line)) {
          used.add(line);
        } else {
          hits.add('${f.path}:${i + 1}: $line');
        }
      }
    }
    expect(hits, isEmpty, reason: hits.join('\n'));
    expect(allowed.where((a) => !used.contains(a)), isEmpty, reason: 'remove allowlist entries that no longer match');
  });

  late Harness h;

  Future<void> open(WidgetTester tester, Widget screen, {required bool dark, Size size = tabletSize, Future<void> Function()? seed, PushState? push}) async {
    h = (await tester.runAsync(Harness.create))!;
    h.seedSite();
    if (seed != null) await tester.runAsync(seed);
    await setSurface(tester, size);
    await tester.pumpWidget(wrap(h, screen, dark: dark, push: push == null ? null : _PushIn(push, h.session)));
    await tester.pump(const Duration(milliseconds: 300));
  }

  /// Lets taps, theme animations and dialog transitions finish. Not
  /// pumpAndSettle: the pending screen spins for ever.
  Future<void> settle(WidgetTester tester) async {
    for (var i = 0; i < 8; i++) {
      await tester.pump(const Duration(milliseconds: 100));
    }
  }

  Future<void> tap(WidgetTester tester, Finder f) async {
    await tester.ensureVisible(f);
    await tester.pump();
    await tester.tap(f);
    await settle(tester);
  }

  /// Waits for work on real I/O (sqflite, PIN hashing) until [f] shows.
  Future<void> waitFor(WidgetTester tester, Finder f) async {
    // Wall-clock limit: a loaded machine needs longer, not more pumps.
    final waited = Stopwatch()..start();
    while (f.evaluate().isEmpty && waited.elapsed < const Duration(seconds: 30)) {
      await tester.runAsync(() => Future<void>.delayed(const Duration(milliseconds: 50)));
      await tester.pump(const Duration(milliseconds: 100));
    }
    expect(f, findsWidgets);
    await settle(tester);
  }

  for (final dark in [false, true]) {
    final mode = dark ? 'dark' : 'light';

    testWidgets('supervisor dialog behind "Keluar" is readable ($mode)', (tester) async {
      await open(tester, const PendingScreen(), dark: dark);
      h.session.phase = Phase.revoked;
      // A cheap hash: the seeded cost 12 one takes seconds to reject a PIN.
      final hash = BCrypt.hashpw('4826', BCrypt.gensalt(logRounds: 4));
      h.session.roster = [RosterGuard(id: 'g-1', name: 'Budi Santoso', role: 'supervisor', pinHash: hash)];
      await tester.tap(find.text('Keluar'));
      await waitFor(tester, find.byType(AlertDialog));
      expectReadable(tester);

      // The one supervisor is preselected. Checked directly as well: a chip
      // paints its fill through Ink, which is easy to miss.
      final chip = tester.widget<ChoiceChip>(find.byType(ChoiceChip));
      expect(chip.selected, isTrue);
      final name = tester.widget<RichText>(find.descendant(of: find.byType(ChoiceChip), matching: find.byType(RichText)));
      final theme = Theme.of(tester.element(find.byType(ChoiceChip)));
      final fill = chip.selectedColor ?? theme.chipTheme.selectedColor ?? theme.colorScheme.secondaryContainer;
      expect(contrast(name.text.style!.color!, fill), greaterThanOrEqualTo(4.5));

      await tester.enterText(find.byKey(const ValueKey('gate-pin')), '999999');
      await tester.pump();
      await tester.tap(find.text('Konfirmasi'));
      await waitFor(tester, find.textContaining('PIN salah'));
      expectReadable(tester);
    });

    testWidgets('supervisor dialog without a supervisor is readable ($mode)', (tester) async {
      await open(tester, const PendingScreen(), dark: dark);
      h.session.phase = Phase.revoked;
      h.session.roster = h.session.roster.where((g) => !g.isSupervisor).toList();
      await tester.tap(find.text('Keluar'));
      await waitFor(tester, find.byType(AlertDialog));
      // D-195: the supervisor PIN is the only way; no tablet account password.
      expect(find.byKey(const ValueKey('gate-user')), findsNothing);
      expect(find.byKey(const ValueKey('gate-pass')), findsNothing);
      expect(find.textContaining('Tidak ada supervisor dengan PIN'), findsOneWidget);
      expectReadable(tester);
    });

    testWidgets('sign-out confirm behind "Keluar" is readable ($mode)', (tester) async {
      h = (await tester.runAsync(Harness.create))!;
      h.seedSite();
      h.session.roster = const [];
      h.session.phase = Phase.pending;
      await setSurface(tester, tabletSize);
      await tester.pumpWidget(wrap(h, const PendingScreen(), dark: dark));
      await settle(tester);
      await tester.tap(find.text('Keluar'));
      await waitFor(tester, find.byType(AlertDialog));
      expectReadable(tester);
    });

    testWidgets('blocked-by-queued-data dialog is readable ($mode)', (tester) async {
      await open(tester, const PendingScreen(), dark: dark);
      await tester.runAsync(() => h.actions.visitorIn(name: 'Andi Wijaya'));
      await tester.tap(find.text('Keluar'));
      await waitFor(tester, find.byType(AlertDialog));
      expect(find.byIcon(AppIcons.cloudUpload), findsOneWidget);
      expectReadable(tester);
    });

    for (final (shape, size) in [('tablet', tabletSize), ('phone', phoneSize)]) {
      testWidgets('pair screen is readable ($mode, $shape)', (tester) async {
        await open(tester, const PairScreen(), dark: dark, size: size);
        expect(find.text('Pindai QR pemasangan'), findsWidgets);
        expectReadable(tester);
      });
    }

    testWidgets('pair screen: typed code, its error box and the wait are readable ($mode)', (tester) async {
      late PairClient client;
      await open(tester, Builder(builder: (_) => PairScreen(client: client)), dark: dark, seed: () async {
        client = PairClient(h.store, post: (url, body) async => (202, {'state': 'awaiting_approval'}));
      });
      await tap(tester, find.text('Ketik kode'));
      await tester.enterText(find.byType(TextField), 'bukan kode');
      await tap(tester, find.text('Lanjut'));
      expect(find.byIcon(AppIcons.circleAlert), findsOneWidget, reason: 'a typed text that is not a pair link shows the error box');
      expectReadable(tester);

      await tap(tester, find.text('Ketik kode'));
      await tester.enterText(find.byType(TextField), 'patrol.test/pair/ABCDE-FGH01');
      await tap(tester, find.text('Lanjut'));
      await waitFor(tester, find.text('Menunggu persetujuan di layar pemilik'));
      expectReadable(tester);
      await tap(tester, find.text('Batal'));
    });

    for (final phase in [Phase.pending, Phase.revoked]) {
      testWidgets('${phase.name} screen is readable ($mode)', (tester) async {
        h = (await tester.runAsync(Harness.create))!;
        h.seedSite();
        h.session.phase = phase;
        await setSurface(tester, tabletSize);
        await tester.pumpWidget(wrap(h, const PendingScreen(), dark: dark));
        await settle(tester);
        expectReadable(tester);
      });
    }

    testWidgets('incident form is readable at every severity ($mode)', (tester) async {
      await open(tester, const IncidentScreen(), dark: dark);
      expectReadable(tester);
      await tap(tester, find.text('Penyusupan'));
      for (final severity in ['Rendah', 'Sedang', 'Tinggi', 'Kritis']) {
        await tap(tester, find.text(severity));
        expectReadable(tester);
      }
      await tap(tester, find.byIcon(AppIcons.x));
      expect(find.byType(AlertDialog), findsOneWidget);
      expectReadable(tester);
    });

    testWidgets('defect form is readable ($mode)', (tester) async {
      await open(tester, const DefectScreen(), dark: dark);
      expectReadable(tester);
      await tap(tester, find.text('Lampu'));
      expectReadable(tester);
    });

    testWidgets('visitor form is readable ($mode)', (tester) async {
      await open(tester, const VisitorInScreen(), dark: dark);
      expectReadable(tester);
      await tester.enterText(find.byType(TextField).first, 'Andi Wijaya');
      await settle(tester);
      expectReadable(tester);
    });

    testWidgets('visitor log is readable, empty and filled ($mode)', (tester) async {
      await open(tester, const VisitorsScreen(), dark: dark);
      expectReadable(tester);
      await tester.runAsync(() async {
        await h.actions.visitorIn(name: 'Andi Wijaya', plate: 'B 1 A', host: 'Ibu Sari', purpose: 'Antar barang');
        await h.actions.visitorIn(name: 'Siti Aminah');
        await h.actions.visitorOut(h.actions.visitors.firstWhere((v) => v.name == 'Siti Aminah'));
      });
      await settle(tester);
      expect(find.text('Siti Aminah'), findsOneWidget);
      expectReadable(tester);
      await tap(tester, find.text('Catat keluar'));
      expect(find.byType(AlertDialog), findsOneWidget);
      expectReadable(tester);
    });

    void expectGraphite(WidgetTester tester) => expect(
        Theme.of(tester.element(find.byType(Scaffold))).extension<BukuColors>(), dark ? BukuColors.graphiteDark : BukuColors.graphiteLight);

    for (final out in [false, true]) {
      testWidgets('clock ${out ? 'out' : 'in'} is readable ($mode)', (tester) async {
        await open(tester, ClockScreen(clockOut: out), dark: dark);
        await settle(tester);
        expect(tester.widget<ButtonStyleButton>(find.byWidgetPredicate((w) => w is FilledButton)).enabled, isTrue);
        expectGraphite(tester);
        expectReadable(tester);
      });
    }

    testWidgets('clock in without a shift is readable ($mode)', (tester) async {
      await open(tester, const ClockScreen(clockOut: false), dark: dark, seed: () async => h.session.guardStatus = const GuardStatus());
      await settle(tester);
      expect(find.byIcon(AppIcons.info), findsOneWidget);
      expectReadable(tester);
    });

    testWidgets('clock-in confirmation is readable on home, which is always dark ($mode)', (tester) async {
      await open(tester, const HomeScreen(), dark: dark);
      final nav = tester.state<NavigatorState>(find.byType(Navigator))..push(MaterialPageRoute<void>(builder: (_) => const ClockScreen(clockOut: false)));
      await settle(tester);
      showMessage(tester.element(find.byType(ListView).last), 'Absen masuk tersimpan.');
      nav.pop();
      await settle(tester);
      final icon = tester.widget<Icon>(find.descendant(of: find.byType(SnackBar), matching: find.byType(Icon)));
      expect(contrast(icon.color!, BukuColors.graphiteDark.action), greaterThanOrEqualTo(3));
    });

    testWidgets('outbox is readable: queued, paused, failed, discard ($mode)', (tester) async {
      await open(tester, const OutboxScreen(), dark: dark, seed: () async {
        for (final kind in ['sos', 'scan', 'incident']) {
          await h.outbox.enqueue(OutboxOp(id: kind, kind: kind, method: 'POST', path: '/x', guardId: 'g-1', label: 'Gerbang Utama', body: const {}), send: false);
        }
        await h.db.db.update('outbox', {'last_code': 'network', 'last_error': 'offline'});
        await h.db.db.update('outbox', {'status': 'failed'}, where: 'id = ?', whereArgs: ['incident']);
        await h.outbox.refreshCounts();
        h.outbox.pauseCode = 'network';
      });
      await waitFor(tester, find.byIcon(AppIcons.siren));
      expect(find.byIcon(AppIcons.circlePause), findsOneWidget);
      expectGraphite(tester);
      expectReadable(tester);
      await tap(tester, find.byType(PopupMenuButton<String>));
      expectReadable(tester);
      await tap(tester, find.text('Hapus dari antrean'));
      expect(find.byType(AlertDialog), findsOneWidget);
      expectReadable(tester);
    });

    testWidgets('SOS alerts are readable, open and none ($mode)', (tester) async {
      await open(tester, const SosAlertsScreen(), dark: dark, seed: () async {
        h.session.sosAlerts = [SosAlert(id: 's-1', guardId: 'g-4', guardName: 'Rina Wulandari', firedAt: DateTime.now().toUtc(), gpsLat: -6.2944, gpsLng: 107.1531)];
      });
      expect(find.text('Tanggapi'), findsOneWidget);
      expectGraphite(tester);
      expectReadable(tester);
      await open(tester, const SosAlertsScreen(), dark: dark);
      expect(find.byIcon(AppIcons.shieldCheck), findsOneWidget);
      expectReadable(tester, atLeast: 3);
    });

    for (final push in PushState.values) {
      testWidgets('tablet info is readable, push ${push.name} ($mode)', (tester) async {
        await open(tester, const DeviceInfoScreen(), dark: dark, push: push);
        await settle(tester);
        expectGraphite(tester);
        expectReadable(tester);
      });
    }
  }
}

/// Every painted text needs 4.5:1 against what is behind it, every icon 3:1
/// (WCAG non-text). Disabled buttons are exempt, as in WCAG.
void expectReadable(WidgetTester tester, {int atLeast = 4}) {
  final bad = <String>{};
  var checked = 0;
  for (final element in find.byType(RichText).evaluate()) {
    var hidden = false;
    final layers = <Color>[];
    element.visitAncestorElements((a) {
      final w = a.widget;
      if ((w is ButtonStyleButton && !w.enabled) || (w is Opacity && w.opacity == 0) || (w is AnimatedOpacity && w.opacity == 0)) {
        hidden = true;
        return false;
      }
      if (w is FadeTransition && w.opacity.value == 0) {
        hidden = true;
        return false;
      }
      final color = switch (w) {
        // Chips paint their fill as ink on the Material, not as a box.
        Ink(decoration: final ShapeDecoration d) => d.color,
        Ink(decoration: final BoxDecoration d) => d.color,
        ColoredBox() => w.color,
        PhysicalModel() => w.color,
        PhysicalShape() => w.color,
        DecoratedBox(decoration: final BoxDecoration d) => d.color,
        DecoratedBox(decoration: final ShapeDecoration d) => d.color,
        _ => null,
      };
      if (color != null && color.a > 0 && (layers.isEmpty || layers.last.a < 1)) layers.add(color);
      return true;
    });
    if (hidden) continue;
    final bg = layers.reversed.fold<Color>(const Color(0xFFFF00FF), (below, top) => Color.alphaBlend(top, below));

    void walk(InlineSpan span, TextStyle inherited) {
      if (span is! TextSpan) return;
      final style = inherited.merge(span.style);
      final text = span.text?.trim() ?? '';
      if (text.isNotEmpty) {
        checked++;
        final isIcon = text.runes.length == 1 && text.runes.first >= 0xE000 && text.runes.first <= 0xF8FF;
        final ratio = contrast(Color.alphaBlend(style.color!, bg), bg);
        if (ratio < (isIcon ? 3.0 : 4.5)) {
          final what = isIcon ? 'icon U+${text.runes.first.toRadixString(16)}' : '"$text"';
          bad.add('$what ${ratio.toStringAsFixed(2)}:1 (${_hex(style.color!)} on ${_hex(bg)})');
        }
      }
      for (final child in span.children ?? const <InlineSpan>[]) {
        walk(child, style);
      }
    }

    walk((element.widget as RichText).text, const TextStyle());
  }
  expect(checked, greaterThanOrEqualTo(atLeast), reason: 'the screen rendered');
  expect(bad, isEmpty, reason: bad.join('\n'));
}

String _hex(Color c) => '#${c.toARGB32().toRadixString(16).padLeft(8, '0')}';
