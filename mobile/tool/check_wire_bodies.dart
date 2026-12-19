// Contract gate (TAQ-94): a tablet request body is a typed class from
// lib/shared/models/wire.g.dart (`SomeBody(...).toJson()`), never a map
// literal. Fails on `body: {...}` passed to OutboxOp( or api.post/put/send in
// lib/, even when `body:` sits lines below the call.
//   dart run tool/check_wire_bodies.dart   (from mobile/, CI: ci-mobile.yml)
import 'dart:io';

// Any receiver ending in api/Api: api, _api, session.api.
final _call = RegExp(r'\b(?:OutboxOp|\w*[aA]pi\.(?:post|put|send))\(');
final _mapBody = RegExp(r'\bbody:\s*(?:const\s+)?(?:<[^>]*>\s*)?\{');

// The allowlist, and nothing else. Outbox.amendBody (a map patch on a persisted
// SosBody) is not one of the checked calls, so it needs no entry.
bool _allowed(String path, String call, bool emptyMap) =>
    // POST /sos/:id/acknowledge reads no body.
    (path.endsWith('lib/features/field_actions.dart') && call.contains("kind: 'sos_ack'") && emptyMap) ||
    // Telemetry beacon: PR 5 (taq-94-telemetry-beacon) types it and removes this entry.
    path.endsWith('lib/core/services/health.dart');

/// `path:line: ...` for every untyped body in [src].
List<String> violations(String path, String src) {
  final out = <String>[];
  for (final c in _call.allMatches(src)) {
    final call = src.substring(c.start, _closeParen(src, c.end));
    for (final b in _mapBody.allMatches(call)) {
      final emptyMap = call.substring(b.end).trimLeft().startsWith('}');
      if (_allowed(path, call, emptyMap)) continue;
      final line = '\n'.allMatches(src.substring(0, c.start + b.start)).length + 1;
      out.add('$path:$line: map literal as `body:` of ${c[0]}...); use a typed body from wire.g.dart');
    }
  }
  return out;
}

// Index just past the `)` closing the call opened before [i]; skips strings and
// line comments. shortcut: a quote inside `${...}` interpolation confuses the
// string skip; a wrong span only widens or narrows what one call is checked for.
int _closeParen(String s, int i) {
  var depth = 1;
  while (i < s.length && depth > 0) {
    final ch = s[i];
    if (ch == '/' && i + 1 < s.length && s[i + 1] == '/') {
      i = s.indexOf('\n', i);
      if (i < 0) return s.length;
    } else if (ch == "'" || ch == '"') {
      i++;
      while (i < s.length && s[i] != ch) {
        if (s[i] == '\\') i++;
        i++;
      }
    } else if (ch == '(') {
      depth++;
    } else if (ch == ')') {
      depth--;
    }
    i++;
  }
  return i;
}

void main() {
  final found = <String>[];
  final files = Directory('lib').listSync(recursive: true).whereType<File>().where((f) => f.path.endsWith('.dart'));
  for (final f in files) {
    final path = f.path.replaceAll(r'\', '/');
    if (path.endsWith('wire.g.dart')) continue;
    found.addAll(violations(path, f.readAsStringSync()));
  }
  if (found.isEmpty) {
    stdout.writeln('check_wire_bodies: every OutboxOp / api.post/put/send body in lib/ is typed.');
    return;
  }
  found.forEach(stderr.writeln);
  stderr.writeln('check_wire_bodies: ${found.length} untyped request body(ies). Add the body to backend/internal/wire and run apigen.');
  exitCode = 1;
}
