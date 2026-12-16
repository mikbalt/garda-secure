import 'dart:async';

import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../core/auth/auth_provider.dart';
import '../../core/database/sync_service.dart';
import '../../core/services/location_service.dart';
import '../../core/services/photo_service.dart';
import '../../l10n/strings.dart';
import '../../shared/widgets/ui.dart';
import '../../theme/app_theme.dart';
import '../../theme/graphite.dart';
import '../field_actions.dart';
import '../home/home_screen.dart' show hm;
import '../../core/services/clock.dart';
import '../../theme/app_icons.dart';

/// Clock in (selfie + GPS, FR-ATT-03) or clock out. Saved to the outbox, so
/// it works offline with the real event time. Graphite, light and dark (D-121).
class ClockScreen extends StatelessWidget {
  const ClockScreen({super.key, required this.clockOut});

  final bool clockOut;

  @override
  Widget build(BuildContext context) => GraphiteScope(child: _ClockView(clockOut: clockOut));
}

class _ClockView extends StatefulWidget {
  const _ClockView({required this.clockOut});

  final bool clockOut;

  @override
  State<_ClockView> createState() => _ClockViewState();
}

class _ClockViewState extends State<_ClockView> {
  LocalPhoto? _selfie;
  Fix? _fix;
  bool _locating = true;
  bool _busy = false;

  @override
  void initState() {
    super.initState();
    unawaited(_locate());
  }

  Future<void> _locate() async {
    final fix = await context.read<FieldActions>().location.current();
    if (mounted) {
      setState(() {
        _fix = fix;
        _locating = false;
      });
    }
  }

  Future<void> _takeSelfie() async {
    final actions = context.read<FieldActions>();
    final site = context.read<DeviceSession>().site!;
    final old = _selfie;
    final p = await actions.photos.take(kind: 'selfie', siteId: site.id, front: true);
    if (p == null || !mounted) return;
    if (old != null) await actions.photos.discard(old);
    setState(() => _selfie = p);
  }

  /// False when the server status says there is no shift in the window.
  bool _inWindow(DeviceSession session) {
    final st = session.guardStatus;
    if (st == null) return true; // unknown (offline): let the server decide
    final shift = st.shift;
    if (shift == null) return false;
    final now = AppClock.now();
    final opens = shift.start.subtract(Duration(minutes: session.siteConfig.clockWindowMinutes));
    return !now.isBefore(opens) && now.isBefore(shift.end);
  }

  Future<void> _submit() async {
    final s = S.of(context);
    final actions = context.read<FieldActions>();
    final online = context.read<Outbox>().online;
    setState(() => _busy = true);
    if (widget.clockOut) {
      await actions.clockOut(fix: _fix);
    } else {
      await actions.clockIn(selfie: _selfie, fix: _fix);
    }
    if (!mounted) return;
    final msg = s.t(widget.clockOut ? 'att.savedOut' : 'att.savedIn');
    showMessage(context, online ? msg : '$msg ${s.t('att.queued')}');
    Navigator.of(context).pop();
  }

  @override
  Widget build(BuildContext context) {
    final s = S.of(context);
    final c = context.buku;
    final session = context.watch<DeviceSession>();
    final shift = session.guardStatus?.shift;
    final out = widget.clockOut;
    final blocked = !out && !_inWindow(session);

    return Scaffold(
      appBar: AppBar(title: Text(s.t(out ? 'att.clockOutTitle' : 'att.clockInTitle'))),
      body: ListView(
        padding: const EdgeInsets.all(20),
        children: [
          Constrained(
            child: Column(crossAxisAlignment: CrossAxisAlignment.stretch, children: [
              SectionCard(
                padding: const EdgeInsets.all(22),
                child: Row(children: [
                  Avatar(initials: session.guard?.initials ?? '', size: 56),
                  const SizedBox(width: 16),
                  Expanded(
                    child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                      Text(session.guard?.name ?? '', style: Theme.of(context).textTheme.titleLarge),
                      const SizedBox(height: 4),
                      Text(
                        shift == null ? s.t('home.noShift') : s.t('home.shiftNow', {'start': hm(shift.start), 'end': hm(shift.end)}),
                        style: TextStyle(color: c.muted),
                      ),
                    ]),
                  ),
                  Column(crossAxisAlignment: CrossAxisAlignment.end, children: [
                    Text(hm(AppClock.now()), style: BukuText.mono(c, size: 30, weight: FontWeight.w600)),
                    Text(session.site?.name ?? '', style: TextStyle(fontSize: 13, color: c.muted)),
                  ]),
                ]),
              ),
              if (blocked) ...[
                const SizedBox(height: 16),
                SectionCard(
                  padding: const EdgeInsets.all(16),
                  color: c.warnBg,
                  borderColor: c.warn,
                  child: Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
                    Icon(AppIcons.info, color: c.warn),
                    const SizedBox(width: 12),
                    Expanded(child: Text(s.t('att.noShift', {'n': session.siteConfig.clockWindowMinutes}), style: const TextStyle(height: 1.45))),
                  ]),
                ),
              ],
              if (!out) ...[
                const SizedBox(height: 20),
                FieldLabel(s.t('att.selfie'), optional: s.t('common.optional')),
                Row(children: [
                  PhotoThumb(path: _selfie?.path, label: s.t('common.addPhoto'), size: 120, onTap: _takeSelfie),
                  const SizedBox(width: 16),
                  Expanded(child: Text(s.t('att.selfieHint'), style: TextStyle(color: c.muted, height: 1.45))),
                ]),
              ],
              const SizedBox(height: 20),
              FieldLabel(s.t('att.gps')),
              Row(children: [
                Icon(
                  _locating ? AppIcons.locate : (_fix != null ? AppIcons.locateFixed : AppIcons.locateOff),
                  color: _locating ? c.muted : (_fix != null ? c.ok : c.warn),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Text(
                    _locating ? s.t('att.gpsWaiting') : (_fix != null ? s.t('att.gpsOk', {'m': _fix!.accuracy.round()}) : s.t('att.gpsNone')),
                    style: TextStyle(color: c.muted),
                  ),
                ),
              ]),
              const SizedBox(height: 32),
              FilledButton.icon(
                style: FilledButton.styleFrom(minimumSize: const Size.fromHeight(60), shape: const CutCornerBorder()),
                onPressed: _busy || blocked ? null : _submit,
                icon: Icon(out ? AppIcons.logOut : AppIcons.logIn),
                label: Text(s.t(out ? 'att.confirmOut' : 'att.confirmIn')),
              ),
            ]),
          ),
        ],
      ),
    );
  }
}
