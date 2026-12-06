#!/usr/bin/env python3
"""telemetry_config.py — Config, what an export pass needs, and the attributes of the resource.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import re
from telemetry_clean import Cleaner, _CLEANER
from telemetry_core import NAME, REDACTED, ROOT, VERSION, parse_pairs, round_id


class Config:
    """What an export pass needs, built once from the settings of an enabled run."""

    def __init__(self, settings):
        from urllib.parse import unquote, urlsplit, urlunsplit
        self.settings = settings
        self.capture_full = settings["FACTORY_OTEL_CAPTURE"] == "full"
        self.gzip = settings["OTEL_EXPORTER_OTLP_COMPRESSION"].strip().lower() != "none"
        raw_timeout = settings["OTEL_EXPORTER_OTLP_TIMEOUT"].strip()
        self.timeout_ms = int(raw_timeout) if raw_timeout.isdigit() and int(raw_timeout) > 0 else 10000
        self.headers = parse_pairs(settings["OTEL_EXPORTER_OTLP_HEADERS"])
        self.round_name = settings["ROUND"]
        self.round_id = round_id(self.round_name)

        endpoint = settings["OTEL_EXPORTER_OTLP_ENDPOINT"].strip()
        self.endpoint_error = None
        self.shown_endpoint = ""
        self.base = None
        self.basic = None
        password = None
        try:
            parts = urlsplit(endpoint)
            host_part = parts.netloc.rpartition("@")[2]
            if parts.scheme.lower() not in ("http", "https"):
                self.endpoint_error = "endpoint: scheme must be http or https"
            userinfo = parts.netloc.rpartition("@")[0] if "@" in parts.netloc else None
            if userinfo is not None:
                user, _, password = userinfo.partition(":")
                user, password = unquote(user), unquote(password)
                self.basic = (user, password)
            self.shown_endpoint = "%s://%s%s" % (parts.scheme.lower(), host_part, parts.path)
            self.base = (parts.scheme.lower(), host_part, parts.path.rstrip("/"), parts.query)
            self._unsplit = urlunsplit
        except ValueError:
            self.endpoint_error = "endpoint: not a valid URL"

        values = [value for _, value in self.headers]
        if password:
            values.append(password)
        self.secret_values = sorted({v for v in values if len(v) >= 8}, key=lambda v: (-len(v), v))
        self.cleaner = Cleaner(self.secret_values)
        _CLEANER[:] = [self.cleaner]    # what the script prints and writes is cleaned with them too

        self.service_name = settings["OTEL_SERVICE_NAME"].strip()
        self.resource_pairs = parse_pairs(settings["OTEL_RESOURCE_ATTRIBUTES"])
        self.resource = self._build_resource()

    def url(self, signal):
        scheme, host_part, path, query = self.base
        return self._unsplit((scheme, host_part, path + "/v1/" + signal, query, ""))

    def _build_resource(self):
        merged = {"service.name": (NAME, False)}
        for key, value in detected_resource({key for key, _ in self.resource_pairs}):
            merged[key] = (value, False)    # computed here, never cleaned
        for key, value in self.resource_pairs:
            merged[key] = (value, True)
        if self.service_name:
            merged["service.name"] = (self.service_name, True)
        merged["factory.round.id"] = (self.round_id, False)
        if self.round_name:
            merged["factory.round.name"] = (self.round_name, True)
        attributes = []
        for key, (value, dirty) in merged.items():
            if dirty:
                if self.cleaner.is_secret_name(key):
                    value = REDACTED
                else:
                    value = self.cleaner.clean(value)[0]
            attributes.append({"key": key, "value": {"stringValue": value}})
        return attributes


# ---------------------------------------------------------------- the resource

HOST_ARCH = {"x86_64": "amd64", "amd64": "amd64", "aarch64": "arm64", "arm64": "arm64", "i386": "x86",
             "i686": "x86", "x86": "x86", "armv7l": "arm32", "ppc64": "ppc64", "ppc64le": "ppc64",
             "s390x": "s390x"}


def base_commit():
    """The commit of the product that state/origin records, or None. Only the hexadecimal word:
    the rest of the line can name a path."""
    try:
        with open(os.path.join(ROOT, "state", "origin"), encoding="utf-8", errors="replace") as handle:
            for line in handle:
                if line.startswith("product-commit:"):
                    word = re.match(r"product-commit:[ \t]*([^\s,]*)", line).group(1)
                    return word if re.fullmatch(r"[0-9a-fA-F]{7,40}", word) else None
    except OSError:
        pass
    return None


def detected_resource(pair_keys):
    """[(key, value)] of the resource attributes the script computes; a pair of
    OTEL_RESOURCE_ATTRIBUTES, whose keys are pair_keys, replaces any of them."""
    import platform
    found = [("service.version", VERSION), ("telemetry.sdk.name", NAME),
             ("telemetry.sdk.language", "python"), ("telemetry.sdk.version", VERSION)]
    if not pair_keys & {"deployment.environment.name", "deployment.environment"}:
        found.append(("deployment.environment.name", "local"))
    system = platform.system().lower()
    machine = platform.machine().lower()
    if system:
        found.append(("os.type", system))
    if machine:
        found.append(("host.arch", HOST_ARCH.get(machine, machine)))
    commit = base_commit()
    if commit:
        found.append(("factory.base_commit", commit))
    return found
