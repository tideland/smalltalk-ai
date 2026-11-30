"""Run the bounded paired experiment using already-built native executables."""

import json
import os
import pathlib
import subprocess
import sys
import tempfile

root = pathlib.Path(sys.argv[1]).resolve()
work = pathlib.Path(tempfile.mkdtemp(prefix="measure-", dir=root))
environment = os.environ.copy()
environment["PATH"] = ""
profiles = {"sqlite": [], "bbolt": [], "sqlite-fullfsync": ["-sqlite-fullfsync"]}
settings = {}
for profile, extra in profiles.items():
    engine = "bbolt" if profile == "bbolt" else "sqlite"
    executable = root / "artifacts" / f"{engine}-darwin-arm64"
    settings[profile] = subprocess.check_output(
        [str(executable), "-mode", "settings", "-path", str(work / f"settings-{profile}.db"), *extra],
        env=environment, text=True,
    ).strip()
    print(settings[profile], flush=True)

rows = []
for size in [1000, 10000]:
    for trial in range(1, 4):
        order = list(profiles) if trial % 2 else list(reversed(profiles))
        for profile in order:
            engine = "bbolt" if profile == "bbolt" else "sqlite"
            executable = root / "artifacts" / f"{engine}-darwin-arm64"
            database = work / f"{profile}-{size}-{trial}.db"
            output = subprocess.check_output(
                [str(executable), "-mode", "measure", "-path", str(database),
                 "-objects", str(size), "-iterations", "30", *profiles[profile]],
                env=environment, text=True,
            )
            parsed = {
                key: int(value) if value.isdigit() else value
                for key, value in (field.split("=", 1) for field in output.strip().split())
            }
            parsed.update(profile=profile, trial=trial)
            rows.append(parsed)
            print(output.strip() + f" profile={profile} trial={trial}", flush=True)

for engine in ["sqlite", "bbolt"]:
    executable = root / "artifacts" / f"{engine}-darwin-arm64"
    database = work / f"{engine}-restart.db"
    written = subprocess.check_output(
        [str(executable), "-mode", "write", "-path", str(database)], env=environment, text=True,
    )
    read = subprocess.check_output(
        [str(executable), "-mode", "read", "-path", str(database)], env=environment, text=True,
    )
    if written != read:
        raise SystemExit("Standalone restart digest mismatch")
    print(f"{engine}: standalone write/read, empty PATH, identical digest PASS", flush=True)

binaries = {binary.name: binary.stat().st_size for binary in sorted((root / "artifacts").iterdir())}
for name, size in binaries.items():
    print(f"binary={name} bytes={size}", flush=True)
(root / "measurements.json").write_text(
    json.dumps({"settings": settings, "binaries": binaries, "measurements": rows}, indent=2) + "\n"
)
