#!/usr/bin/env bash
# Builds playtrail.apk without Gradle: Go server as native lib + small Java WebView app.
set -euo pipefail
cd "$(dirname "$0")"
ROOT="$(pwd)/.."

SDK="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-${LOCALAPPDATA:-}/Android/Sdk}}"
[ -n "$SDK" ] && [ -d "$SDK" ] || { echo "ANDROID_HOME is not set or does not exist" >&2; exit 1; }

BT="${ANDROID_BUILD_TOOLS:-}"
if [ -z "$BT" ]; then
  if [ -d "$SDK/build-tools/35.0.0" ]; then
    BT="$SDK/build-tools/35.0.0"
  else
    BT="$(ls -d "$SDK"/build-tools/* 2>/dev/null | sort -V | tail -n1)"
  fi
fi

JAR="${ANDROID_JAR:-}"
if [ -z "$JAR" ]; then
  if [ -f "$SDK/platforms/android-35/android.jar" ]; then
    JAR="$SDK/platforms/android-35/android.jar"
  else
    JAR="$(ls -d "$SDK"/platforms/android-*/android.jar 2>/dev/null | sort -V | tail -n1)"
  fi
fi

EXE="" BAT=""
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*)
    EXE=".exe"
    BAT=".bat"
    export JAVA_HOME="${JAVA_HOME:-/c/Program Files/Eclipse Adoptium/jdk-17.0.21.10002-hotspot}"
    export PATH="$JAVA_HOME/bin:/c/Program Files/Go/bin:$PATH"
    ;;
esac

OUT="$(pwd)/build"
rm -rf "$OUT/apk" && mkdir -p "$OUT/apk/res/mipmap-xxxhdpi" "$OUT/apk/classes" "$OUT/apk/lib/arm64-v8a"

# 1. Go server for Android arm64 (pure Go SQLite, no cgo needed)
(cd "$ROOT/app" && GOOS=android GOARCH=arm64 CGO_ENABLED=0 \
  go build -trimpath -ldflags="-s -w" -o "$OUT/apk/lib/arm64-v8a/libplaytrail.so" ./cmd/playtrail)

# 2. Resources + manifest
cp -r res/. "$OUT/apk/res/"
cp "$ROOT/app/web/static/icons/icon-192.png" "$OUT/apk/res/mipmap-xxxhdpi/ic_launcher.png"
"$BT/aapt2$EXE" compile --dir "$OUT/apk/res" -o "$OUT/apk/res.zip"
# v0.6.0-beta.4 -> 60004, v0.6.0 -> 60099: Android only installs an update with a higher number. Without a tag: 50, as before 0.6.0-beta.4.
NAME="${VERSION:-v0.0.0-dev}" NAME="${NAME#v}" CODE=50
if [[ "$NAME" =~ ^([0-9]+)\.([0-9]+)\.([0-9]+)(-[a-z]+\.([0-9]+))?$ ]]; then
  PRE="${BASH_REMATCH[5]:-99}"
  CODE=$((BASH_REMATCH[1] * 1000000 + BASH_REMATCH[2] * 10000 + BASH_REMATCH[3] * 100 + PRE))
elif [ -n "${VERSION:-}" ]; then
  echo "VERSION must look like v1.2.3 or v1.2.3-beta.4, not $VERSION" >&2
  exit 1
fi
"$BT/aapt2$EXE" link -I "$JAR" --manifest AndroidManifest.xml --version-name "$NAME" --version-code "$CODE" -A assets -o "$OUT/apk/base.apk" "$OUT/apk/res.zip"

# 3. Java -> dex
javac -encoding UTF-8 -source 11 -target 11 -nowarn -classpath "$JAR" -d "$OUT/apk/classes" $(find src -name '*.java')
# Net.java is plain Java: check its rules on the computer before packing
mkdir -p "$OUT/test" && javac -encoding UTF-8 -d "$OUT/test" src/app/playtrail/local/Net.java test/app/playtrail/local/NetTest.java && java -cp "$OUT/test" app.playtrail.local.NetTest
"$BT/d8$BAT" --release --min-api 29 --lib "$JAR" --output "$OUT/apk" $(find "$OUT/apk/classes" -name '*.class')

# 4. Add dex + native lib, align, sign
(cd "$OUT/apk" && jar -u -M -f base.apk classes.dex lib/arm64-v8a/libplaytrail.so)
"$BT/zipalign$EXE" -f -p 4 "$OUT/apk/base.apk" "$OUT/apk/aligned.apk"

KS="$(pwd)/playtrail.keystore"
KS_PASS="${ANDROID_KEYSTORE_PASS:-playtrail}"
KS_ALIAS="${ANDROID_KEY_ALIAS:-playtrail}"
if [ -n "${ANDROID_KEYSTORE_BASE64:-}" ]; then
  printf '%s' "$ANDROID_KEYSTORE_BASE64" | base64 -d > "$KS"
elif [ -n "${GITHUB_ACTIONS:-}" ]; then
  # A throwaway key would stop every installed copy from updating, so a GitHub build needs the real one.
  echo "ANDROID_KEYSTORE_BASE64 is not set: add the signing key as a repository secret." >&2
  exit 1
elif [ ! -f "$KS" ]; then
  keytool -genkeypair -keystore "$KS" -alias "$KS_ALIAS" -keyalg RSA -keysize 2048 -validity 10000 \
    -storepass "$KS_PASS" -keypass "$KS_PASS" -dname "CN=Playtrail local build" >/dev/null
fi
"$BT/apksigner$BAT" sign --ks "$KS" --ks-key-alias "$KS_ALIAS" --ks-pass "pass:$KS_PASS" --out "$OUT/playtrail.apk" "$OUT/apk/aligned.apk"
"$BT/apksigner$BAT" verify --print-certs "$OUT/playtrail.apk"
ls -la "$OUT/playtrail.apk"
