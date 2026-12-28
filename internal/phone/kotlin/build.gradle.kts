buildscript {
    repositories { mavenCentral() }
    dependencies { classpath("com.chaquo.python:gradle:17.2.0") }
}
plugins {
    id("com.android.library")
    id("org.jetbrains.kotlin.android")
}
apply(plugin = "com.chaquo.python")
android {
    namespace = "zeekrlite.internal.phone"
    defaultConfig {
        ndk { abiFilters += "arm64-v8a" }
        consumerProguardFiles("consumer-rules.pro")
    }
}
dependencies {
    implementation("com.amap.api:3dmap:10.0.600")
}
configure<com.chaquo.python.ChaquopyExtension> {
    defaultConfig {
        version = "3.13"
        pip {
            install("certifi==2025.11.12")
            install("pycryptodome==3.21.0")
        }
        pyc { src = false; pip = false }
    }
}
