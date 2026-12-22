import 'dart:async';
import 'dart:io';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';

import '../../l10n/strings.dart';
import '../../shared/models/wire.g.dart';
import '../api/api_client.dart';
import '../auth/auth_provider.dart';
import 'push_message.dart';
import 'push_platform.dart';

export 'push_message.dart';
export 'push_platform.dart';

// Push notifications through Firebase Cloud Messaging: the server sends
// high-priority *data* messages so a tablet reacts at once (an SOS from
// another post, approval/revocation, roster changes) instead of waiting for
// its next poll. Push only speeds things up — polling continues (slower while
// push is healthy, never slower than every 60 s for SOS).
//
// Firebase is initialised from `--dart-define` values (no
// google-services.json, no Google Services Gradle plugin). Without them the
// app runs exactly as before: push disabled, normal polling.

// ── the service ─────────────────────────────────────────────────────────────

/// Push status shown on the Device Info screen and sent in the health beacon.
enum PushState { unconfigured, denied, tokenPending, active, error }

class PushService extends ChangeNotifier with WidgetsBindingObserver {
  PushService({
    required this.session,
    this.config = PushConfig.build,
    PushTransport? transport,
    PushNotifier? notifier,
    PushFlagStore? flags,
    this.retryDelays = const [Duration(seconds: 15), Duration(seconds: 30), Duration(minutes: 1), Duration(minutes: 2), Duration(minutes: 5), Duration(minutes: 10)],
    String? platform,
  })  : _transport = transport ?? (config.configured ? FirebasePushTransport() : null),
        _notifier = notifier ?? LocalPushNotifier(),
        _flags = flags ?? FilePushFlagStore(),
        platform = platform ?? (!kIsWeb && Platform.isIOS ? 'ios' : 'android');

  final DeviceSession session;
  final PushConfig config;
  final PushTransport? _transport;
  final PushNotifier _notifier;
  final PushFlagStore _flags;
  final List<Duration> retryDelays;

  /// `platform` of `PUT /device/push-token`.
  final String platform;

  /// Opens what a tapped notification points at (wired in main).
  void Function(String payload)? onOpen;

  /// Errors worth keeping in the local error log (wired in main).
  void Function(Object error, StackTrace? stack)? onError;

  PushPermission permission = PushPermission.notDetermined;
  Object? lastError;

  bool _started = false;
  bool _initFailed = false;
  String? _token;
  String? _registeredToken;
  Timer? _retry;
  int _attempt = 0;
  bool _disposed = false;
  final _subs = <StreamSubscription<Object?>>[];

  static const _phasesWithDevice = {Phase.login, Phase.pending, Phase.locked, Phase.unlocked};

  // The phase gate for push refreshes, defined once.
  static const _noDevicePhases = {Phase.booting, Phase.setup, Phase.login};
  bool get _canRefresh => !_noDevicePhases.contains(session.phase);

  bool get _ready => _started && !_initFailed && config.configured && _transport != null;

  /// Firebase is up: asking for permission / resending the token can help.
  bool get canRetry => _ready;

  /// The token the server has (null until `PUT /device/push-token` succeeded).
  String? get registeredToken => _registeredToken;

  PushState get state {
    if (!config.configured || _transport == null) return PushState.unconfigured;
    if (_initFailed) return PushState.error;
    if (!_started) return PushState.tokenPending;
    if (permission != PushPermission.granted) return PushState.denied;
    if (_token == null || _registeredToken != _token) return PushState.tokenPending;
    return PushState.active;
  }

  /// Configured, permission granted and the token registered: SOS polling
  /// may slow down (DeviceSession.sosPollInterval).
  bool get healthy => state == PushState.active;

  /// Connects the device session's hooks to this service.
  void attach() {
    session.pushHealthy = () => healthy;
    session.onRegistered = session.onApproved = () => unawaited(_onDeviceReady());
    session.beforeSignOut = unregister;
  }

  /// Initialises Firebase and the notification channels, then registers the
  /// token. Does nothing (state `unconfigured`) without the build values.
  Future<void> start() async {
    if (_started) return;
    _started = true;
    final t = _transport;
    if (!config.configured || t == null) {
      _notify();
      return;
    }
    try {
      await t.init(config).timeout(const Duration(seconds: 20));
      final s = S(session.locale.languageCode);
      await _notifier.init(onTap: _open, channelDescriptions: {
        PushChannels.sos: s.t('push.channelSos'),
        PushChannels.patrol: s.t('push.channelPatrol'),
        PushChannels.system: s.t('push.channelSystem'),
      });
    } catch (e, st) {
      _initFailed = true;
      lastError = e;
      onError?.call(e, st);
      _notify();
      return;
    }
    _subs
      ..add(t.messages.listen((d) => unawaited(handle(PushMessage.fromData(d)))))
      ..add(t.opened.listen((d) {
        final p = PushMessage.fromData(d).tapPayload;
        if (p != null) _open(p);
      }))
      ..add(t.tokenRefresh.listen((token) {
        _token = token;
        unawaited(register());
      }));
    WidgetsBinding.instance.addObserver(this);
    permission = await _permission(t.permission);
    await _consumeFlags();
    String? launch;
    try {
      launch = await _notifier.launchPayload();
      launch ??= PushMessage.fromData(await t.initialMessage() ?? const {}).tapPayload;
    } catch (_) {}
    if (launch != null) _open(launch);
    await register();
    // Restarted while waiting for approval: the operator is at the tablet.
    if (session.phase == Phase.pending) await _askIfUndetermined();
    _notify();
  }

  /// Sends the token to the server (`PUT /device/push-token`); retried with
  /// backoff while it fails. Also called on token refresh and after every
  /// device (re)registration and approval.
  Future<void> register() async {
    final t = _transport;
    if (!_ready || t == null) return;
    if (session.device == null || !_phasesWithDevice.contains(session.phase)) return;
    _retry?.cancel();
    try {
      final token = _token ??= await t.token();
      if (token == null || token.isEmpty) throw StateError('no FCM token');
      await session.api.put('/device/push-token', body: PushTokenBody(token: token, platform: platform).toJson());
      _registeredToken = token;
      _attempt = 0;
      lastError = null;
    } on ApiException catch (e) {
      lastError = e;
      // Signed out or revoked: a new registration starts over.
      if (e.code != 'auth_expired' && e.code != 'device_revoked') _scheduleRetry(slow: !e.retryable);
    } catch (e, st) {
      // No Google Play services, FCM unreachable, …
      lastError = e;
      onError?.call(e, st);
      _scheduleRetry();
    }
    _notify();
  }

  void _scheduleRetry({bool slow = false}) {
    if (_disposed || retryDelays.isEmpty) return;
    final delay = slow ? const Duration(minutes: 30) : retryDelays[_attempt < retryDelays.length ? _attempt : retryDelays.length - 1];
    _attempt++;
    _retry?.cancel();
    _retry = Timer(delay, () => unawaited(register()));
  }

  /// Registration done on the device login screen (the operator is there),
  /// or an admin approved the tablet (or re-activated it): send the token and
  /// ask for the notification permission.
  Future<void> _onDeviceReady() async {
    await register();
    await _askIfUndetermined();
  }

  Future<void> _askIfUndetermined() async {
    if (_ready && permission == PushPermission.notDetermined) await requestPermission();
  }

  /// Asks for the notification permission (Device Info: "ask again").
  Future<PushPermission> requestPermission() async {
    final t = _transport;
    if (!_ready || t == null) return permission;
    permission = await _permission(t.requestPermission);
    _notify();
    if (permission == PushPermission.granted && _registeredToken == null) unawaited(register());
    return permission;
  }

  /// Opens the app's notification settings (Android refuses a third prompt).
  Future<bool> openSettings() async {
    try {
      return await const MethodChannel('securepatrol/app').invokeMethod<bool>('openNotificationSettings') ?? false;
    } catch (_) {
      return false;
    }
  }

  Future<PushPermission> _permission(Future<PushPermission> Function() f) async {
    try {
      return await f();
    } catch (e) {
      lastError = e;
      return permission;
    }
  }

  /// Device sign-out: the server forgets the token (errors ignored) and the
  /// next device account gets a new one.
  Future<void> unregister() async {
    _retry?.cancel();
    _attempt = 0;
    try {
      await session.api.delete('/device/push-token', timeout: const Duration(seconds: 5)).timeout(const Duration(seconds: 8));
    } catch (_) {}
    final t = _transport;
    if (_ready && t != null) {
      try {
        await t.deleteToken().timeout(const Duration(seconds: 5));
      } catch (_) {}
    }
    _token = null;
    _registeredToken = null;
    _notify();
  }

  /// Reacts to one message (foreground; the background handler only shows
  /// the notification and leaves a flag).
  Future<void> handle(PushMessage m) async {
    if (m.kind == PushKind.unknown || !_canRefresh) return;
    final inUse = session.phase == Phase.locked || session.phase == Phase.unlocked;
    // A message about another site (e.g. sent just before the tablet moved)
    // refreshes data but does not ring.
    final otherSite = m.siteId.isNotEmpty && session.site != null && session.site!.id != m.siteId;
    final ring = inUse && !otherSite;
    // A new alert rings before the refresh: the alarm never waits on the
    // network. An sos_ack cancels only after the refresh confirms it (TAQ-122).
    if (ring && (m.kind == PushKind.sos || m.kind == PushKind.patrolNotStarted)) await _show(m);
    await _refresh({?m.kind.refresh}, sosAcks: {if (m.kind == PushKind.sosAck) m.refId});
  }

  /// The only place that maps a refresh to a DeviceSession call.
  /// Runs in enum order. One failure does not skip the rest.
  Future<void> _refresh(Set<PushRefresh> what, {Set<String> sosAcks = const {}}) async {
    for (final r in PushRefresh.values.where(what.contains)) {
      try {
        await switch (r) {
          PushRefresh.device => session.refreshDevice(),
          PushRefresh.sync => session.syncReference(),
          PushRefresh.sos => session.refreshSos().then((ok) => _cancelIfAcknowledged(sosAcks, ok)),
          PushRefresh.status => session.guard == null ? Future<void>.value() : session.refreshGuardStatus(),
        };
      } catch (e, st) {
        if (r == PushRefresh.sos) await _keepAcks(sosAcks);
        onError?.call(e, st);
      }
    }
  }

  /// Cancels the SOS alarms of [refIds] the server no longer lists as
  /// unacknowledged ([refreshed]: the list was just re-read). An ack the
  /// server does not confirm leaves the alarm ringing.
  Future<void> _cancelIfAcknowledged(Set<String> refIds, bool refreshed) async {
    if (refIds.isEmpty) return;
    if (!refreshed) {
      debugPrint('push: sos_ack for ${refIds.join(' ')} not checked (server unreachable); alarm kept');
      return _keepAcks(refIds);
    }
    for (final id in refIds) {
      if (session.sosAlerts.any((a) => a.id == id)) {
        debugPrint('push: sos_ack for $id dropped, the server still lists the SOS as active');
      } else {
        await _cancel(sosNotificationId(id));
      }
    }
  }

  /// Leaves unchecked acks for the next resume.
  Future<void> _keepAcks(Set<String> refIds) async {
    try {
      for (final id in refIds) {
        await _flags.addSosAck(id);
      }
    } catch (_) {}
  }

  Future<void> _show(PushMessage m) async {
    final note = noteFor(m, patrolTitle: S(session.locale.languageCode).t('push.patrolTitle'));
    if (note == null) return;
    try {
      await _notifier.show(note);
    } catch (e, st) {
      onError?.call(e, st);
    }
  }

  Future<void> _cancel(int id) async {
    try {
      await _notifier.cancel(id);
    } catch (_) {}
  }

  void _open(String payload) => onOpen?.call(payload);

  /// Catches up on what arrived while the app was in the background.
  @visibleForTesting
  Future<void> onResumed() async {
    await _consumeFlags();
    final t = _transport;
    if (!_ready || t == null) return;
    final before = permission;
    permission = await _permission(t.permission);
    if (permission != before) {
      _notify();
      if (permission == PushPermission.granted && _registeredToken == null) unawaited(register());
    }
  }

  Future<void> _consumeFlags() async {
    if (!_canRefresh) return;
    PushPending p;
    try {
      p = await _flags.take();
    } catch (_) {
      return;
    }
    await _refresh({...p.refresh, if (p.sosAcks.isNotEmpty) PushRefresh.sos}, sosAcks: p.sosAcks);
  }

  @override
  void didChangeAppLifecycleState(AppLifecycleState state) {
    if (state == AppLifecycleState.resumed) unawaited(onResumed());
  }

  void _notify() {
    if (!_disposed) notifyListeners();
  }

  @override
  void dispose() {
    _disposed = true;
    _retry?.cancel();
    for (final s in _subs) {
      unawaited(s.cancel());
    }
    if (_started) WidgetsBinding.instance.removeObserver(this);
    super.dispose();
  }
}
