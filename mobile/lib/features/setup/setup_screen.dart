import 'dart:async';

import 'package:flutter/material.dart';
import 'package:mobile_scanner/mobile_scanner.dart';
import 'package:provider/provider.dart';

import '../../core/auth/auth_provider.dart';
import '../../core/auth/pairing.dart';
import '../../core/services/health.dart';
import '../../l10n/strings.dart';
import '../../shared/widgets/brand.dart';
import '../../theme/app_theme.dart';
import '../device/sign_out.dart';
import '../../theme/app_icons.dart';

/// Split layout of the onboarding screens: brand panel with the three
/// onboarding steps on tablets, the form alone on phones.
class OnboardingFrame extends StatelessWidget {
  const OnboardingFrame({super.key, required this.step, required this.child});

  /// 0 = scan the pairing QR, 1 = waiting for Setujui.
  final int step;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final s = S.of(context);
    final wide = MediaQuery.sizeOf(context).width >= 900;
    final form = SafeArea(
      child: Center(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(28),
          child: ConstrainedBox(constraints: const BoxConstraints(maxWidth: 460), child: child),
        ),
      ),
    );
    if (!wide) return Scaffold(backgroundColor: context.buku.surface, body: form);
    final steps = [s.t('pair.title'), s.t('pair.waitingTitle')];
    return Scaffold(
      backgroundColor: context.buku.surface,
      body: Row(
        children: [
          Expanded(
            flex: 5,
            child: BrandBackdrop(
              child: SafeArea(
                child: Padding(
                  padding: const EdgeInsets.all(44),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(children: [
                        const BrandMark(onDark: true),
                        const SizedBox(width: 14),
                        Text('GARDA', style: TextStyle(color: _panel.text, fontSize: 20, fontWeight: FontWeight.w600)),
                      ]),
                      const Spacer(),
                      Text(
                        s.lang == 'en' ? 'Post tablet setup' : 'Pengaturan tablet pos jaga',
                        style: TextStyle(color: _panel.text, fontSize: 30, fontWeight: FontWeight.w600, height: 1.2, letterSpacing: -0.4),
                      ),
                      const SizedBox(height: 28),
                      for (var i = 0; i < steps.length; i++) _StepRow(index: i, label: steps[i], state: i < step ? 1 : (i == step ? 0 : -1)),
                      const Spacer(),
                    ],
                  ),
                ),
              ),
            ),
          ),
          Expanded(flex: 6, child: form),
        ],
      ),
    );
  }
}

/// The brand panel is ink in both themes, so what sits on it is always taken
/// from the dark tokens.
const _panel = BukuColors.dark;

class _StepRow extends StatelessWidget {
  const _StepRow({required this.index, required this.label, required this.state});

  final int index;
  final String label;

  /// 1 done, 0 current, -1 upcoming.
  final int state;

  @override
  Widget build(BuildContext context) {
    final done = state == 1, current = state == 0;
    return Padding(
      padding: const EdgeInsets.only(bottom: 16),
      child: Row(children: [
        Container(
          width: 34,
          height: 34,
          alignment: Alignment.center,
          decoration: BoxDecoration(
            shape: BoxShape.circle,
            color: done ? _panel.ok : (current ? _panel.action : null),
            border: done || current ? null : Border.all(color: _panel.borderStrong),
          ),
          child: done
              ? Icon(AppIcons.check, size: 18, color: _panel.okBg)
              : Text('${index + 1}', style: TextStyle(color: current ? _panel.actionFg : _panel.muted, fontWeight: FontWeight.w600)),
        ),
        const SizedBox(width: 14),
        Expanded(
          child: Text(label, style: TextStyle(color: current ? _panel.text : _panel.muted, fontSize: 16, fontWeight: current ? FontWeight.w600 : FontWeight.w400)),
        ),
      ]),
    );
  }
}

class _Heading extends StatelessWidget {
  const _Heading({required this.title, required this.subtitle});

  final String title;
  final String subtitle;

  @override
  Widget build(BuildContext context) => Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (MediaQuery.sizeOf(context).width < 900) ...[const BrandMark(), const SizedBox(height: 24)],
          Text(title, style: Theme.of(context).textTheme.headlineMedium),
          const SizedBox(height: 8),
          Text(subtitle, style: TextStyle(fontSize: 15, color: context.buku.muted, height: 1.45)),
          const SizedBox(height: 28),
        ],
      );
}

/// First launch, and after the tablet's session ended: scan the pairing QR
/// on the issuer's screen (or type its address), then wait for Setujui
/// (D-195). The server, realm and offline token come with the approval.
class PairScreen extends StatefulWidget {
  const PairScreen({super.key, this.client});

  /// Injected by tests; the app builds one on the session's secure store.
  final PairClient? client;

  @override
  State<PairScreen> createState() => _PairScreenState();
}

class _PairScreenState extends State<PairScreen> {
  late final PairClient _client = widget.client ?? PairClient(context.read<DeviceSession>().store);
  PairLink? _link; // set while waiting for Setujui
  String? _error;
  bool _offline = false;
  Timer? _poll;

  @override
  void dispose() {
    _poll?.cancel();
    super.dispose();
  }

  Future<void> _start(String? raw) async {
    if (raw == null || _link != null) return;
    final s = S.of(context);
    final session = context.read<DeviceSession>();
    final link = PairLink.parse(raw);
    if (link == null) return setState(() => _error = s.t('pair.notPairQr'));
    try {
      await session.checkPairServer(link.server);
    } on OutboxNotEmpty {
      if (mounted) await showOutboxBlocked(context, s.t('dev.serverBlocked'));
      return;
    }
    setState(() {
      _link = link;
      _error = null;
      _offline = false;
    });
    await _redeem();
  }

  /// Polls redeem every 2 s with the same install ID until approved or dead (D-194).
  Future<void> _redeem() async {
    final link = _link;
    if (link == null) return;
    final out = await _client.redeem(link, AppInfo.model);
    if (!mounted || _link != link) return;
    switch (out) {
      case PairWaiting(:final offline):
        setState(() => _offline = offline);
        _poll = Timer(const Duration(seconds: 2), _redeem);
      case PairEnrolled(:final config, :final refreshToken):
        await context.read<DeviceSession>().pair(config, refreshToken);
      case PairFailed(:final reason):
        setState(() {
          _link = null;
          _error = S.of(context).t(switch (reason) {
            'pair_code_invalid' || 'pair_code_expired' || 'pair_code_used' || 'pair_denied' || 'pair_approval_expired' => 'pair.err.$reason',
            'insecure' => 'login.insecure',
            _ => 'pair.err.server',
          });
        });
    }
  }

  void _cancel() {
    _poll?.cancel();
    setState(() => _link = null);
  }

  Future<void> _scan() async {
    final raw = await Navigator.of(context).push<String>(MaterialPageRoute(builder: (_) => const _PairScanner()));
    await _start(raw);
  }

  Future<void> _type() async {
    final s = S.of(context);
    var typed = '';
    final raw = await showDialog<String>(
      context: context,
      builder: (ctx) => AlertDialog(
        title: Text(s.t('pair.typeTitle')),
        content: TextField(
          autofocus: true,
          autocorrect: false,
          keyboardType: TextInputType.url,
          decoration: InputDecoration(labelText: s.t('pair.typeLabel'), hintText: s.t('pair.typeHint')),
          onChanged: (v) => typed = v,
          onSubmitted: (v) => Navigator.pop(ctx, v),
        ),
        actions: [
          TextButton(onPressed: () => Navigator.pop(ctx), child: Text(s.t('common.cancel'))),
          FilledButton(onPressed: () => Navigator.pop(ctx, typed), child: Text(s.t('pair.typeSubmit'))),
        ],
      ),
    );
    await _start(raw);
  }

  @override
  Widget build(BuildContext context) {
    final s = S.of(context);
    final c = context.buku;
    if (_link != null) {
      return OnboardingFrame(
        step: 1,
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.stretch,
          children: [
            _Heading(title: s.t('pair.waitingTitle'), subtitle: s.t('pair.waitingBody', {'device': AppInfo.model})),
            Row(children: [
              const SizedBox(width: 18, height: 18, child: CircularProgressIndicator(strokeWidth: 2.4)),
              const SizedBox(width: 12),
              Expanded(child: Text(s.t(_offline ? 'pair.offline' : 'pair.checking'), style: TextStyle(color: c.muted))),
            ]),
            const SizedBox(height: 32),
            OutlinedButton(onPressed: _cancel, child: Text(s.t('common.cancel'))),
          ],
        ),
      );
    }
    return OnboardingFrame(
      step: 0,
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          _Heading(title: s.t('pair.title'), subtitle: s.t('pair.subtitle')),
          if (_error != null) ...[
            Container(
              padding: const EdgeInsets.all(14),
              decoration: BoxDecoration(color: c.dangerBg, borderRadius: BorderRadius.circular(12), border: Border.all(color: c.danger)),
              child: Row(children: [
                Icon(AppIcons.circleAlert, color: c.danger),
                const SizedBox(width: 10),
                Expanded(child: Text(_error!, style: TextStyle(color: c.danger))),
              ]),
            ),
            const SizedBox(height: 20),
          ],
          FilledButton.icon(onPressed: _scan, icon: const Icon(AppIcons.scanQrCode), label: Text(s.t('pair.scan'))),
          const SizedBox(height: 12),
          OutlinedButton.icon(onPressed: _type, icon: const Icon(AppIcons.keyboard), label: Text(s.t('pair.type'))),
          const SizedBox(height: 20),
          const _LanguageSwitch(),
        ],
      ),
    );
  }
}

/// The camera, until the first QR; pops with its text.
class _PairScanner extends StatefulWidget {
  const _PairScanner();

  @override
  State<_PairScanner> createState() => _PairScannerState();
}

class _PairScannerState extends State<_PairScanner> {
  final _controller = MobileScannerController(formats: const [BarcodeFormat.qrCode]);
  bool _done = false;

  @override
  void dispose() {
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: Text(S.of(context).t('pair.scan'))),
        body: MobileScanner(
          controller: _controller,
          onDetect: (capture) {
            final raw = capture.barcodes.isEmpty ? null : capture.barcodes.first.rawValue;
            if (raw == null || _done) return;
            _done = true;
            Navigator.of(context).pop(raw);
          },
        ),
      );
}

class _LanguageSwitch extends StatelessWidget {
  const _LanguageSwitch();

  @override
  Widget build(BuildContext context) {
    final session = context.watch<DeviceSession>();
    return Center(
      child: SegmentedButton<String>(
        segments: const [ButtonSegment(value: 'id', label: Text('Indonesia')), ButtonSegment(value: 'en', label: Text('English'))],
        selected: {session.locale.languageCode},
        showSelectedIcon: false,
        onSelectionChanged: (v) => session.setLanguage(v.first),
      ),
    );
  }
}
