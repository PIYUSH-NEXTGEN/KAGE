"""Check that the OpenAPI draft examples use valid UTF-16 (end-exclusive) offsets.

Run from anywhere:
    python scripts/check_offsets.py

Requires PyYAML.
"""

from pathlib import Path
import sys

try:
    import yaml
except ImportError:
    sys.stderr.write("PyYAML is required: pip install pyyaml\n")
    raise SystemExit(2)


ROOT = Path(__file__).resolve().parent.parent
SPEC_PATH = ROOT / "docs" / "openapi.yaml"


def utf16_len(text: str) -> int:
    return len(text.encode("utf-16-le")) // 2


def utf16_slice(text: str, start: int, end: int) -> str:
    if not (0 <= start < end <= utf16_len(text)):
        raise ValueError(f"span [{start}, {end}) out of bounds for UTF-16 length {utf16_len(text)}")
    return text.encode("utf-16-le")[start * 2 : end * 2].decode("utf-16-le")


def example_pairs(path_item: dict):
    """Yield (example_name, request_example, response_example) for status 200."""
    request_content = path_item["post"]["requestBody"]["content"]["application/json"]
    request_examples = request_content.get("examples", {})
    response_examples = path_item["post"]["responses"]["200"]["content"]["application/json"].get(
        "examples", {}
    )
    for name, request_example in request_examples.items():
        response_example = response_examples.get(name)
        yield name, request_example, response_example


class Checker:
    def __init__(self):
        self.checks = 0
        self.failures = []

    def check(self, condition, message):
        self.checks += 1
        if not condition:
            self.failures.append(message)


def main():
    spec = yaml.safe_load(SPEC_PATH.read_text(encoding="utf-8"))
    paths = spec["paths"]
    c = Checker()

    anonymize_sessions = {"session_id": None, "mapping": {}, "original": None}

    for endpoint in ("/api/v1/detect", "/api/v1/anonymize"):
        for name, request_example, response_example in example_pairs(paths[endpoint]):
            where = f"{endpoint} example '{name}'"
            c.check(response_example is not None, f"{where}: missing response example")
            if response_example is None:
                continue
            text = request_example["value"]["text"]
            expected = request_example.get("x-expected-matches", [])
            detections = response_example["value"]["detections"]
            c.check(
                len(detections) == len(expected),
                f"{where}: expected {len(expected)} detections, got {len(detections)}",
            )
            for exp in expected:
                matches = [
                    d
                    for d in detections
                    if d["entity_type"] == exp["entity_type"]
                    and d["start"] == exp["start"]
                    and d["end"] == exp["end"]
                ]
                c.check(bool(matches), f"{where}: no detection for expected {exp}")
                if not matches:
                    continue
                try:
                    extracted = utf16_slice(text, exp["start"], exp["end"])
                except ValueError as error:
                    c.check(False, f"{where}: {error}")
                    continue
                c.check(
                    extracted == exp["value"],
                    f"{where}: UTF-16 slice {extracted!r} != expected {exp['value']!r}",
                )

            if endpoint == "/api/v1/anonymize":
                decision_by_span = {
                    (d["start"], d["end"], d["entity_type"]): d
                    for d in request_example["value"]["detections"]
                }
                response_by_span = {
                    (d["start"], d["end"], d["entity_type"]): d for d in detections
                }
                parts = []
                cursor = 0
                accepted = []
                for det in sorted(
                    detections, key=lambda d: d["start"]
                ):
                    decision = decision_by_span[(det["start"], det["end"], det["entity_type"])]
                    c.check(
                        decision["action"] in ("accept", "reject"),
                        f"{where}: invalid action {decision['action']}",
                    )
                    if decision["action"] != "accept":
                        c.check(
                            response_by_span[(det["start"], det["end"], det["entity_type"])][
                                "replacement"
                            ]
                            is None,
                            f"{where}: rejected detection must have null replacement",
                        )
                        continue
                    replacement = decision["replacement"]
                    if replacement is None:
                        replacement = det["replacement"]
                    c.check(isinstance(replacement, str), f"{where}: missing replacement string")
                    if not isinstance(replacement, str):
                        continue
                    parts.append(utf16_slice(text, cursor, det["start"]))
                    parts.append(replacement)
                    cursor = det["end"]
                    accepted.append((det, replacement))
                parts.append(utf16_slice(text, cursor, utf16_len(text)))
                reconstructed = "".join(parts)
                c.check(
                    reconstructed == response_example["value"]["anonymized_text"],
                    f"{where}: reconstructed {reconstructed!r} != anonymized_text "
                    f"{response_example['value']['anonymized_text']!r}",
                )
                for det, replacement in accepted:
                    original_value = utf16_slice(text, det["start"], det["end"])
                    anonymize_sessions["mapping"][replacement] = original_value
                anonymize_sessions["session_id"] = response_example["value"].get("session_id")
                anonymize_sessions["original"] = text

    for name, request_example, response_example in example_pairs(paths["/api/v1/restore"]):
        where = f"/api/v1/restore example '{name}'"
        c.check(response_example is not None, f"{where}: missing response example")
        if response_example is None:
            continue
        session_id = request_example["value"]["session_id"]
        c.check(
            session_id == anonymize_sessions["session_id"],
            f"{where}: session_id does not match anonymize response example",
        )
        text = request_example["value"]["text"]
        restored = text
        for placeholder, original_value in anonymize_sessions["mapping"].items():
            restored = restored.replace(placeholder, original_value)
        c.check(
            restored == response_example["value"]["restored_text"],
            f"{where}: restored text {restored!r} != "
            f"{response_example['value']['restored_text']!r}",
        )

    # Confirm the main example actually exercises UTF-16 surrogate pairs.
    detect_example = paths["/api/v1/detect"]["post"]["requestBody"]["content"]["application/json"][
        "examples"
    ]["unicode_email_phone"]["value"]["text"]
    c.check(
        utf16_len(detect_example) > len(detect_example),
        "detect example must contain a non-BMP character so UTF-16 offsets differ from code points",
    )

    if c.failures:
        for failure in c.failures:
            sys.stderr.write(f"FAIL: {failure}\n")
        sys.stderr.write(f"{len(c.failures)} of {c.checks} checks failed\n")
        return 1
    print(f"OK: {c.checks} offset checks passed ({SPEC_PATH.relative_to(ROOT)})")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
