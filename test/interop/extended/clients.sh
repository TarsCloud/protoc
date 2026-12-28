# Sourced by run_4x4.sh. Kotlin shares generated bindings between both roles.
build_kotlin() {
    local dest="$RPC_WORK/kotlin" entry jar cp=""
    local -a entries
    mkdir -p "$dest"
    (cd "$SCRIPT_DIR" && "$TARSC_BIN" --kotlin_out="$dest/gen" common.tars complex.tars)
    # TarsJava's Gradle wrapper ships a compiler and matching stdlib.
    # Use SDK and Netty jars at compile time to avoid a second Kotlin stdlib.
    if [[ -n ${INTEROP_GRADLE_HOME:-} ]]; then
        local lib="${TARSJAVA_DIR:-$WORKSPACE/java}/examples/tars-native-server/build/install/tars-native-server/lib"
        for jar in "$lib"/tars-*.jar "$lib"/netty-*.jar "$INTEROP_GRADLE_HOME"/lib/kotlin-stdlib-*.jar; do
            [[ -f "$jar" ]] || { echo "Missing $jar" >&2; return 1; }
            cp="${cp:+$cp:}$jar"
        done
        "${KOTLIN_JAVA:-$JAVA_BIN}" -cp "$INTEROP_GRADLE_HOME/lib/*" org.jetbrains.kotlin.cli.jvm.K2JVMCompiler \
            -no-stdlib -no-reflect -jvm-target 21 -classpath "$cp" -d "$dest/classes" "$dest/gen" \
            "$SCRIPT_DIR/extended/KotlinClient.kt" "$SCRIPT_DIR/extended/KotlinServer.kt"
        return
    fi
    # kotlinc does not expand JVM classpath wildcards.
    IFS=: read -r -a entries <<< "$TARSJAVA_CP"
    for entry in "${entries[@]}"; do
        if [[ "$entry" == */\* ]]; then
            for jar in "${entry%/*}"/*.jar; do cp="${cp:+$cp:}$jar"; done
        else
            cp="${cp:+$cp:}$entry"
        fi
    done
    "${KOTLINC:-kotlinc}" -classpath "$cp" -d "$dest/classes" "$dest/gen" "$SCRIPT_DIR/extended/KotlinClient.kt" \
        "$SCRIPT_DIR/extended/KotlinServer.kt"
}

build_android_client() {
    local dest="$RPC_WORK/android" java_root="${TARSJAVA_DIR:-$WORKSPACE/java}"
    local version codec client
    version=""
    if [[ -z ${TARS_CODEC_JAR:-} || -z ${TARS_ANDROID_JAR:-} ]]; then
        version=$(sed -n 's/^tars = "\(.*\)"$/\1/p' "$java_root/gradle/libs.versions.toml")
    fi
    codec="${TARS_CODEC_JAR:-$java_root/tars-codec/build/libs/tars-codec-$version.jar}"
    client="${TARS_ANDROID_JAR:-$java_root/tars-android/build/libs/tars-android-$version.jar}"
    for jar in "$codec" "$client"; do
        [[ -f "$jar" ]] || { echo "Missing $jar. Build :tars-codec:jar :tars-android:jar first." >&2; return 1; }
    done
    mkdir -p "$dest/classes"
    (cd "$SCRIPT_DIR" && "$TARSC_BIN" --android_out="client:$dest/gen" common.tars complex.tars)
    "$JAVAC_BIN" --release 8 -encoding UTF-8 -cp "$codec:$client" -d "$dest/classes" \
        "$dest"/gen/prx/*/*.java "$SCRIPT_DIR/extended/AndroidClient.java"
    if (( android_jvm )); then
        ANDROID_JVM_CP="$dest/classes:$codec:$client"
        return
    fi
    : "${ANDROID_JAR:?Set ANDROID_JAR to the SDK platform android.jar}"
    : "${TARS_ANDROID_SERIAL:?Select a running Android emulator using TARS_ANDROID_SERIAL}"
    "${JAVA_HOME:+$JAVA_HOME/bin/}jar" cf "$dest/probe.jar" -C "$dest/classes" .
    d8 --min-api 21 --lib "$ANDROID_JAR" --output "$dest/dex.jar" "$dest/probe.jar" "$codec" "$client"
    ANDROID_REMOTE="/data/local/tmp/${RPC_WORK##*/}.jar"
    adb -s "$TARS_ANDROID_SERIAL" push "$dest/dex.jar" "$ANDROID_REMOTE"
    adb -s "$TARS_ANDROID_SERIAL" shell chmod 444 "$ANDROID_REMOTE"
}
