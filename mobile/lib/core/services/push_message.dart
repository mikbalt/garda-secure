// Imports no plugin package: parsing and the kind table are testable without one.
import 'dart:io';

import 'package:flutter/foundation.dart';

/// Firebase project values from the build (`--dart-define=SP_FCM_*`).
class PushConfig {
  const PushConfig({this.apiKey = '', this.appId = '', this.projectId = '', this.senderId = '', this.iosAppId = ''});

  final String apiKey;

  /// Android app id (`1:<sender>:android:<hash>`).
  final String appId;
  final String projectId;
  final String senderId;

  /// iOS app id (optional; push stays off on iOS without it).
  final String iosAppId;

  static const build = PushConfig(
    apiKey: String.fromEnvironment('SP_FCM_API_KEY'),
    appId: String.fromEnvironment('SP_FCM_APP_ID'),
    projectId: String.fromEnvironment('SP_FCM_PROJECT_ID'),
    senderId: String.fromEnvironment('SP_FCM_SENDER_ID'),
    iosAppId: String.fromEnvironment('SP_FCM_IOS_APP_ID'),
  );

  String get platformAppId => !kIsWeb && Platform.isIOS ? iosAppId : appId;

  bool get configured => apiKey.isNotEmpty && platformAppId.isNotEmpty && projectId.isNotEmpty && senderId.isNotEmpty;
}

/// What the app reloads. Declaration order is the run order (device first:
/// a revoked or moved tablet must be known before the rest reloads).
/// `.name` is the format stored in the `push_pending` file: do not rename a value.
enum PushRefresh { device, sync, sos, status }

/// Message types of the server (`data.type`), and what each one reloads.
enum PushKind {
  sos('sos', PushRefresh.sos),
  sosAck('sos_ack', PushRefresh.sos),
  patrolNotStarted('patrol_not_started', PushRefresh.status),
  deviceStatus('device_status', PushRefresh.device),
  sync('sync', PushRefresh.sync),
  unknown('', null);

  const PushKind(this.wire, this.refresh);

  /// `data.type` on the wire.
  final String wire;

  /// What the app must reload after this message; null: nothing.
  final PushRefresh? refresh;

  static PushKind parse(String type) => type.isEmpty ? unknown : values.firstWhere((k) => k.wire == type, orElse: () => unknown);
}

/// One FCM data message: `{type, site_id, ref_id, title, body}` (all strings).
class PushMessage {
  const PushMessage({required this.kind, this.type = '', this.siteId = '', this.refId = '', this.title = '', this.body = ''});

  factory PushMessage.fromData(Map<String, dynamic> data) {
    String s(String k) => data[k] == null ? '' : '${data[k]}'.trim();
    final type = s('type');
    return PushMessage(
      kind: PushKind.parse(type),
      type: type,
      siteId: s('site_id'),
      refId: s('ref_id'),
      title: s('title'),
      body: s('body'),
    );
  }

  final PushKind kind;
  final String type;
  final String siteId;
  final String refId;
  final String title;
  final String body;

  /// Where tapping a notification about this message leads.
  String? get tapPayload => switch (kind) {
        PushKind.sos || PushKind.sosAck => 'sos:$refId',
        PushKind.patrolNotStarted => 'home',
        _ => null,
      };
}

/// Android notification channels.
class PushChannels {
  static const sos = 'garda_sos';
  static const patrol = 'garda_patrol';
  static const system = 'garda_system';
}

/// A local notification to show.
class PushNote {
  const PushNote({required this.id, required this.channel, required this.title, this.body, required this.payload});

  final int id;
  final String channel;
  final String title;
  final String? body;
  final String payload;
}

/// Stable notification id for [key] (FNV-1a, 31 bit) — the same in the
/// background isolate and the app, so an acknowledgement cancels the SOS.
int notificationId(String key) {
  var h = 0x811c9dc5;
  for (final c in key.codeUnits) {
    h ^= c;
    h = (h * 0x01000193) & 0xffffffff;
  }
  return h & 0x7fffffff;
}

int sosNotificationId(String refId) => notificationId('sos:$refId');

/// The notification for [m], or null for types that only refresh data.
PushNote? noteFor(PushMessage m, {String patrolTitle = 'GARDA'}) {
  switch (m.kind) {
    case PushKind.sos:
      final what = m.body.isNotEmpty ? m.body : m.title;
      return PushNote(
        id: sosNotificationId(m.refId),
        channel: PushChannels.sos,
        title: what.isEmpty ? 'SOS' : 'SOS · $what',
        body: m.body.isNotEmpty && m.title.isNotEmpty ? m.title : null,
        payload: m.tapPayload!,
      );
    case PushKind.patrolNotStarted:
      return PushNote(
        id: notificationId('patrol:${m.refId}'),
        channel: PushChannels.patrol,
        title: m.title.isNotEmpty ? m.title : patrolTitle,
        body: m.body.isEmpty ? null : m.body,
        payload: m.tapPayload!,
      );
    default:
      return null;
  }
}
