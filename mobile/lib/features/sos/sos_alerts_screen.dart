import 'package:flutter/material.dart';
import 'package:provider/provider.dart';

import '../../core/auth/auth_provider.dart';
import '../../l10n/strings.dart';
import '../../shared/widgets/ui.dart';
import '../../theme/app_theme.dart';
import '../../theme/graphite.dart';
import '../field_actions.dart';
import '../home/home_screen.dart' show hm;
import '../../theme/app_icons.dart';

/// Unacknowledged SOS alerts of the site (from any tablet). Supervisors can
/// acknowledge them here; other guards see who needs help and where. Graphite,
/// light and dark (D-121).
class SosAlertsScreen extends StatelessWidget {
  const SosAlertsScreen({super.key});

  static const routeName = 'sos-alerts';

  @override
  Widget build(BuildContext context) => const GraphiteScope(child: _SosAlertsView());
}

class _SosAlertsView extends StatelessWidget {
  const _SosAlertsView();

  @override
  Widget build(BuildContext context) {
    final s = S.of(context);
    final c = context.buku;
    final session = context.watch<DeviceSession>();
    final canAck = session.guard?.isSupervisor ?? false;
    final alerts = session.sosAlerts;
    return Scaffold(
      appBar: AppBar(title: Text(s.t('sos.alertsTitle'))),
      body: RefreshIndicator(
        onRefresh: session.refreshSos,
        child: ListView(
          padding: const EdgeInsets.all(20),
          children: [
            if (alerts.isEmpty)
              Padding(
                padding: const EdgeInsets.only(top: 80),
                child: Column(children: [
                  Icon(AppIcons.shieldCheck, size: 52, color: c.ok),
                  const SizedBox(height: 12),
                  Text(s.t('sos.none'), style: TextStyle(color: c.muted, fontSize: 16)),
                ]),
              ),
            for (final a in alerts)
              Padding(
                padding: const EdgeInsets.only(bottom: 12),
                child: Constrained(
                  child: SectionCard(
                    borderColor: c.sos,
                    padding: const EdgeInsets.all(20),
                    child: Row(children: [
                      IconTile(icon: AppIcons.siren, color: c.danger, size: 52),
                      const SizedBox(width: 16),
                      Expanded(
                        child: Column(crossAxisAlignment: CrossAxisAlignment.start, children: [
                          Text(s.t('sos.alertBy', {'name': a.guardName ?? '—'}), style: Theme.of(context).textTheme.titleMedium),
                          const SizedBox(height: 4),
                          Text(
                            [hm(a.firedAt), if (a.gpsLat != null) '${a.gpsLat!.toStringAsFixed(5)}, ${a.gpsLng!.toStringAsFixed(5)}'].join(' · '),
                            style: BukuText.mono(c, color: c.muted),
                          ),
                        ]),
                      ),
                      if (canAck)
                        FilledButton(
                          style: FilledButton.styleFrom(backgroundColor: c.sos, foregroundColor: c.sosFg, shape: const CutCornerBorder()),
                          onPressed: () async {
                            await context.read<FieldActions>().acknowledgeSos(a);
                            if (context.mounted) showMessage(context, s.t('sos.acked'));
                          },
                          child: Text(s.t('sos.ack')),
                        ),
                    ]),
                  ),
                ),
              ),
          ],
        ),
      ),
    );
  }
}
