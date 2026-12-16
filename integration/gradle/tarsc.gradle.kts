// Apply in a project with a pinned tarsc.lock. Resolve once before starting Gradle.
val compiler = providers.environmentVariable("TARSC_EXECUTABLE")
val idlRoot = layout.projectDirectory.dir("idl")
val generated = layout.buildDirectory.dir("generated/tars")

tasks.register<Exec>("generateTars") {
    inputs.file(compiler)
    inputs.file("tarsc.lock")
    inputs.files(fileTree(idlRoot) { include("**/*.tars") })
    outputs.dir(generated)
    doFirst {
        commandLine(compiler.get(), "-I", idlRoot.asFile.absolutePath,
            "--java_out=" + generated.get().asFile.absolutePath,
            idlRoot.file("hello.tars").asFile.absolutePath)
    }
}
