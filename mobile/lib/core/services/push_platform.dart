import 'dart:io';
import 'dart:ui' show DartPluginRegistrant;

import 'package:firebase_core/firebase_core.dart';
import 'package:firebase_messaging/firebase_messaging.dart';
import 'package:flutter/foundation.dart';
import 'package:flutter_local_notifications/flutter_local_notifications.dart';
import 'package:path_provider/path_provider.dart';

import 'push_message.dart';

// ── platform seams (faked in tests) ─────────────────────────────────────────

enum PushPermission { granted, denied, notDetermined }

/// The messaging service (Firebase Cloud Messaging in the app).
abstract class PushTransport {
  Future<void> init(PushConfig config);
  Future<PushPermission> permission();

  /// Android 13+ POST_NOTIFICATIONS / iOS alert+sound+badge.
  Future<PushPermission> requestPermission();
  Future<String?> token();
  Stream<String> get tokenRefresh;

  /// Data of messages received while the app is in the foreground.
  Stream<Map<String, dynamic>> get messages;

  /// Data of system-shown (notification-type) messages the user tapped.
  Stream<Map<String, dynamic>> get opened;
  Future<Map<String, dynamic>?> initialMessage();
  Future<void> deleteToken();
}

class FirebasePushTransport implements PushTransport {
  FirebaseMessaging get _m => FirebaseMessaging.instance;

  static PushPermission _map(AuthorizationStatus s) => switch (s) {
        AuthorizationStatus.authorized || AuthorizationStatus.provisional => PushPermission.granted,
        AuthorizationStatus.denied || AuthorizationStatus.deniedPermanently => PushPermission.denied,
        AuthorizationStatus.notDetermined => PushPermission.notDetermined,
      };

  @override
  Future<void> init(PushConfig config) async {
    await Firebase.initializeApp(options: _options(config));
    FirebaseMessaging.onBackgroundMessage(pushBackgroundHandler);
  }

  static FirebaseOptions _options(PushConfig c) => FirebaseOptions(apiKey: c.apiKey, appId: c.platformAppId, messagingSenderId: c.senderId, projectId: c.projectId);

  @override
  Future<PushPermission> permission() async => _map((await _m.getNotificationSettings()).authorizationStatus);

  @override
  Future<PushPermission> requestPermission() async => _map((await _m.requestPermission(alert: true, badge: true, sound: true)).authorizationStatus);

  // firebase_messaging 17 deprecates registration tokens in favour of
  // register()/onRegistered (Firebase Installation IDs for "direct send").
  // The backend sends through the FCM HTTP v1 API with registration tokens
  // (D-057), so keep them until the backend contract is migrated.
  @override
  // ignore: deprecated_member_use
  Future<String?> token() => _m.getToken();

  @override
  // ignore: deprecated_member_use
  Stream<String> get tokenRefresh => _m.onTokenRefresh;

  @override
  Stream<Map<String, dynamic>> get messages => FirebaseMessaging.onMessage.map((m) => m.data);

  @override
  Stream<Map<String, dynamic>> get opened => FirebaseMessaging.onMessageOpenedApp.map((m) => m.data);

  @override
  Future<Map<String, dynamic>?> initialMessage() async => (await _m.getInitialMessage())?.data;

  @override
  // ignore: deprecated_member_use
  Future<void> deleteToken() => _m.deleteToken();
}

/// Shows local notifications.
abstract class PushNotifier {
  Future<void> init({void Function(String payload)? onTap, Map<String, String> channelDescriptions = const {}});
  Future<void> show(PushNote note);
  Future<void> cancel(int id);

  /// Payload of the notification that launched the app, if any.
  Future<String?> launchPayload();
}

class LocalPushNotifier implements PushNotifier {
  LocalPushNotifier([FlutterLocalNotificationsPlugin? plugin]) : _p = plugin ?? FlutterLocalNotificationsPlugin();

  final FlutterLocalNotificationsPlugin _p;
  Map<String, String> _descriptions = const {};

  /// Monochrome status-bar icon (`res/drawable/ic_stat_garda.xml`, kept in
  /// release builds by `res/raw/keep.xml`).
  static const icon = 'ic_stat_garda';

  static bool get _supported => !kIsWeb && (Platform.isAndroid || Platform.isIOS);

  static final _sosVibration = Int64List.fromList([0, 900, 400, 900, 400, 900]);

  static AndroidNotificationChannel _channel(String id, Map<String, String> d) => switch (id) {
        PushChannels.sos => AndroidNotificationChannel(PushChannels.sos, 'SOS',
            description: d[id],
            importance: Importance.max,
            playSound: true,
            enableVibration: true,
            vibrationPattern: _sosVibration,
            audioAttributesUsage: AudioAttributesUsage.alarm),
        PushChannels.patrol => AndroidNotificationChannel(PushChannels.patrol, 'Patroli', description: d[id], importance: Importance.defaultImportance),
        _ => AndroidNotificationChannel(PushChannels.system, 'Sistem', description: d[id], importance: Importance.low, playSound: false, enableVibration: false),
      };

  @override
  Future<void> init({void Function(String payload)? onTap, Map<String, String> channelDescriptions = const {}}) async {
    _descriptions = channelDescriptions;
    if (!_supported) return;
    await _p.initialize(
      settings: const InitializationSettings(
        android: AndroidInitializationSettings(icon),
        iOS: DarwinInitializationSettings(requestAlertPermission: false, requestBadgePermission: false, requestSoundPermission: false),
      ),
      onDidReceiveNotificationResponse: onTap == null
          ? null
          : (r) {
              final p = r.payload;
              if (p != null && p.isNotEmpty) onTap(p);
            },
    );
    final android = _p.resolvePlatformSpecificImplementation<AndroidFlutterLocalNotificationsPlugin>();
    for (final id in const [PushChannels.sos, PushChannels.patrol, PushChannels.system]) {
      await android?.createNotificationChannel(_channel(id, channelDescriptions));
    }
  }

  @override
  Future<void> show(PushNote n) async {
    if (!_supported) return;
    final ch = _channel(n.channel, _descriptions);
    final sos = n.channel == PushChannels.sos;
    await _p.show(
      id: n.id,
      title: n.title,
      body: n.body,
      notificationDetails: NotificationDetails(
        android: AndroidNotificationDetails(
          ch.id,
          ch.name,
          channelDescription: ch.description,
          icon: icon,
          importance: ch.importance,
          priority: sos ? Priority.max : Priority.defaultPriority,
          playSound: ch.playSound,
          enableVibration: ch.enableVibration,
          vibrationPattern: ch.vibrationPattern,
          audioAttributesUsage: ch.audioAttributesUsage,
          category: sos ? AndroidNotificationCategory.alarm : AndroidNotificationCategory.reminder,
          visibility: sos ? NotificationVisibility.public : NotificationVisibility.private,
          ticker: n.title,
        ),
        iOS: const DarwinNotificationDetails(presentAlert: true, presentSound: true, presentBanner: true, presentList: true),
      ),
      payload: n.payload,
    );
  }

  @override
  Future<void> cancel(int id) async {
    if (_supported) await _p.cancel(id: id);
  }

  @override
  Future<String?> launchPayload() async {
    if (!_supported) return null;
    final d = await _p.getNotificationAppLaunchDetails();
    return d?.didNotificationLaunchApp == true ? d!.notificationResponse?.payload : null;
  }
}

/// Refresh flags written by the background isolate. A tiny plain file, not
/// the encrypted kv cache: opening that database from a second isolate would
/// mean a second SQLite connection and loading the field key (which
/// [FieldCipher.load] creates when it cannot be read — the app would then
/// drop its data). The flags hold no personal data.
abstract class PushFlagStore {
  Future<void> add(PushRefresh r);

  /// Returns and clears the pending refreshes.
  Future<Set<PushRefresh>> take();
}

class FilePushFlagStore implements PushFlagStore {
  Future<File> _file() async => File('${(await getApplicationSupportDirectory()).path}${Platform.pathSeparator}push_pending');

  /// Comma-separated [PushRefresh.name]s; names this build does not know are dropped.
  static Set<PushRefresh> parse(String s) {
    final byName = PushRefresh.values.asNameMap();
    return {for (final e in s.split(',')) ?byName[e.trim()]};
  }

  static Future<Set<PushRefresh>> _read(File f) async {
    if (!await f.exists()) return <PushRefresh>{};
    return parse(await f.readAsString());
  }

  @override
  Future<void> add(PushRefresh r) async {
    final f = await _file();
    final cur = await _read(f)..add(r);
    await f.writeAsString(cur.map((e) => e.name).join(','), flush: true);
  }

  @override
  Future<Set<PushRefresh>> take() async {
    final f = await _file();
    final cur = await _read(f);
    if (cur.isNotEmpty) await f.delete();
    return cur;
  }
}

class MemoryPushFlagStore implements PushFlagStore {
  final Set<PushRefresh> flags = {};

  @override
  Future<void> add(PushRefresh r) async => flags.add(r);

  @override
  Future<Set<PushRefresh>> take() async {
    final out = {...flags};
    flags.clear();
    return out;
  }
}

/// FCM background handler (app in the background or not running). Runs in
/// its own isolate without app state: show the notification and leave a
/// refresh flag for the app.
@pragma('vm:entry-point')
Future<void> pushBackgroundHandler(RemoteMessage message) async {
  try {
    DartPluginRegistrant.ensureInitialized();
    final m = PushMessage.fromData(message.data);
    if (m.kind == PushKind.unknown) return;
    final r = m.kind.refresh;
    if (r != null) {
      try {
        await FilePushFlagStore().add(r);
      } catch (e) {
        debugPrint('push: flag not stored: $e');
      }
    }
    final note = noteFor(m);
    if (note == null && m.kind != PushKind.sosAck) return;
    final notifier = LocalPushNotifier();
    await notifier.init();
    if (m.kind == PushKind.sosAck) {
      await notifier.cancel(sosNotificationId(m.refId));
    } else {
      await notifier.show(note!);
    }
  } catch (e) {
    debugPrint('push background: $e');
  }
}
