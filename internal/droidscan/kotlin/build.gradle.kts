// The Kotlin of the native module droidscan: an Android library, which mygo
// build adds to the app's Gradle build. The build sets its SDK levels, Java
// and Kotlin, and its dependency on MyGo's host library (dev.mygo), which
// brings coroutines: add only what the implementation uses.
plugins {
    id("com.android.library")
    id("org.jetbrains.kotlin.android")
}

android {
    namespace = "com.github.oboo.moho.internal.droidscan"
}

dependencies {
    // QR scanning without Google Play services, which many phones here lack:
    // the Flutter app's scanner (mobile/flutter/android/app/build.gradle.kts).
    implementation("com.journeyapps:zxing-android-embedded:4.3.0")
}
