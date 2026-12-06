#!/usr/bin/env python3
"""telemetry_reader.py — Reader, the parser of the session files of pi and Claude Code.

A module of bin/telemetry.py: it is imported, never run.
"""
import os
import re
from decimal import Decimal
from telemetry_commands import (
    SKILL_PROMPT, _merged, _queued_text, _skill_name, call_skills, command_kind,
    command_tokens, dispatch_runs, model_failure, tool_failure)
from telemetry_core import MAX_TEXT, item_span_id, sha, trace_id
from telemetry_record import _number, _time_ns
from telemetry_session import (
    ID_CHARS, MAX_ASKS, MAX_CALLS, MAX_KEPT, MAX_QUEUED, MAX_SKILLS, SHELL_TOOLS,
    WORKTREE_PATH, _copy_session, _count, _dec, _dumps, _fmt, _iso_seconds, _ms_seconds, _name, _parse_json,
    _text_parts, _tokens)


class Reader:
    """The state of one session file at a cursor, and the records of what it reads from there."""

    def __init__(self, ctx, path, kind, generation, state):
        self.ctx, self.path, self.kind, self.generation, self.s = ctx, path, kind, generation, state
        base = os.path.basename(path)
        self.session = "%s/%s" % (kind, base[:-len(".jsonl")] if base.endswith(".jsonl") else base)
        self.records = []
        self.content = 0
        self.held = None            # Claude Code: the response that is not complete
        self.checkpoint = None      # (offset, state, number of records) at its first line
        self.args = {}              # call id -> arguments text, from this run (full capture only)
        self.prompts = {}           # offset -> prompt text, from this run (full capture only)

    # ------------------------------------------------------------ lines

    def feed(self, start, raw):
        obj = _parse_json(raw)
        if obj is None:
            return
        if self.kind == "claude" and obj.get("isSidechain") is True:
            return
        moment = _iso_seconds(obj.get("timestamp"))
        # the timestamp of a queued prompt is when it was sent, not when the line was written
        queued = self.kind == "claude" and _queued_text(obj) is not None
        try:
            if self.kind == "pi":
                self.pi_line(start, obj, moment)
            else:
                self.claude_line(start, obj, moment)
        except (TypeError, ValueError, KeyError, AttributeError, IndexError, OverflowError, RecursionError):
            pass    # a line of a shape nobody foresaw is skipped: it never stops the file
        if moment is not None and not queued:
            self.s["time"] = _fmt(moment)
            if self.s["first"] is None:
                self.s["first"] = self.s["time"]

    def pi_line(self, start, obj, moment):
        s, kind = self.s, obj.get("type")
        if kind == "session":
            s["conversation"] = _name(obj.get("id")) or s["conversation"]
            s["cwd"] = _name(obj.get("cwd")) or s["cwd"]
        elif kind == "session_info":
            s["agent"] = _name(obj.get("name")) or s["agent"]
        elif kind == "model_change":
            s["model"] = _name(obj.get("modelId")) or s["model"]
            s["cmodel"] = _name(obj.get("modelId")) or s["cmodel"]
            s["provider"] = _name(obj.get("provider")) or s["provider"]
        elif kind == "compaction":
            self.compaction(start, _name(obj.get("id")), obj.get("usage"), moment, obj.get("tokensBefore"))
        elif kind == "message" and isinstance(obj.get("message"), dict):
            message = obj["message"]
            role = message.get("role")
            if role == "user":
                self.complete_turn()
                when = _ms_seconds(message.get("timestamp"))
                text = _text_parts(message.get("content")) or ""
                self.prompt(start, text, when if when is not None else moment)
                match = SKILL_PROMPT.match(text)
                s["skill"] = _skill_name(match.group(1)) if match else None
            elif role == "assistant":
                self.complete_turn()
                self.pi_response(start, obj, message, moment)
            elif role == "toolResult":
                self.pi_result(message, moment)

    def claude_line(self, start, obj, moment):
        s, kind = self.s, obj.get("type")
        s["conversation"] = _name(obj.get("sessionId")) or s["conversation"]
        s["agent"] = _name(obj.get("agentName")) or s["agent"]
        s["cwd"] = _name(obj.get("cwd")) or s["cwd"]
        message = obj.get("message") if isinstance(obj.get("message"), dict) else None
        if kind == "assistant" and message is not None:
            self.claude_part(start, message, moment)
        elif kind == "user" and message is not None:
            content = message.get("content")
            results = [p for p in content if isinstance(p, dict) and p.get("type") == "tool_result"] \
                if isinstance(content, list) else []
            if results:
                s["prompt"] = None
                s["skill"] = None
                for part in results:
                    self.claude_result(part, moment)
                return
            if isinstance(content, str) or (isinstance(content, list) and any(
                    isinstance(p, dict) and p.get("type") == "text" for p in content)):
                self.take_queued()
                self.finalize_held()
                self.complete_turn()
                self.prompt(start, _text_parts(content) or "", moment,
                            summary=obj.get("isCompactSummary") is True)
        elif kind == "system" and obj.get("subtype") == "compact_boundary":
            meta = obj.get("compactMetadata") if isinstance(obj.get("compactMetadata"), dict) else {}
            self.compaction(start, _name(obj.get("uuid")), None, moment, meta.get("preTokens"),
                            meta.get("postTokens"), meta.get("durationMs"))
        elif kind == "cost-state":      # the running total of the session; the last line counts
            total = _number(obj.get("totalCostUSD"))
            s["cost"] = None if total is None else str(total)
        elif _queued_text(obj) is not None:
            self.queue(start, _queued_text(obj), moment)

    # ------------------------------------------------------------ prompts and items

    def prompt(self, start, text, when, summary=False):
        """A prompt line. when is its time in seconds; a compaction summary was not sent to the agent."""
        s = self.s
        if not summary:
            moment = when if when is not None else _dec(s["time"])
            nanos = None if moment is None else _time_ns(moment)
            s["asked"] = None if nanos is None else [sha(text.strip(), 16), nanos]
        item = self.prompt_item(text)
        if item:
            s["item"] = item
        s["prompt"] = start
        s["skill"] = None
        if self.ctx.full:
            self.prompts = {start: text[:MAX_KEPT]}

    def queue(self, start, text, when):
        """A prompt taken while the agent was working: noted, and handled by take_queued."""
        moment = when if when is not None else _dec(self.s["time"])
        nanos = None if moment is None else _time_ns(moment)
        self.s["queued"].append([start, nanos, sha(text.strip(), 16), self.prompt_item(text)])
        del self.s["queued"][:-MAX_QUEUED]

    def take_queued(self):
        """The queued prompts take effect, in their order: before the response they reach."""
        s = self.s
        queued, s["queued"] = s["queued"], []
        for offset, when, digest, item in queued:
            self.finalize_held()
            self.complete_turn()
            if item:
                s["item"] = item
            s["prompt"] = offset
            s["skill"] = None
            s["asked"] = None if when is None else [digest, when]

    def prompt_item(self, text):
        items = self.ctx.items
        match = re.match(r"^\s*Item (" + ID_CHARS + r"+):", text)
        if match and match.group(1) in items:
            return match.group(1)
        found = [i for i in items if re.search(r"(?<!" + ID_CHARS + r")board/" + re.escape(i) + "-", text)]
        return found[0] if len(found) == 1 else None

    def choose(self, names):
        """(item, source) of a response or a compaction: prompt, path, holder, or (None, None)."""
        s, items = self.s, self.ctx.items
        if s["item"] in items:
            return s["item"], "prompt"
        if names:
            wanted = [i for i, row in items.items() if row["worktree"] in names]
            if len(wanted) == 1:
                return wanted[0], "path"
        if s["agent"]:
            held = [i for i, row in items.items() if s["agent"] in row["holders"]]
            if len(held) == 1:
                return held[0], "holder"
        return None, None

    # ------------------------------------------------------------ records

    def agent_attrs(self):
        attrs = {"agent.kind": self.kind}
        name = self.s["agent"]
        if name:
            attrs["agent.name"] = name
            attrs["gen_ai.agent.name"] = name
            if name in self.ctx.roles:
                attrs["agent.role"] = self.ctx.roles[name]
            if name in self.ctx.panes:
                attrs["agent.pane"] = self.ctx.panes[name]
        return attrs

    def item_attrs(self, item, source):
        if not item:
            return {}
        return {"factory.item.id": item, "factory.item.source": source}

    def scope(self, item, names=None):
        """The factory.scope of what a response, or a compaction, makes."""
        if item:
            return "item"
        if self.ctx.roles.get(self.s["agent"]) == "tester":
            return "integration"
        return "integration" if names and "_integration" in names else "round"

    def session_span(self, key):
        """The span identifier of the open agent.session of a trace of this file."""
        return self.span_id("agent.session", "%s\0%d" % (key, self.s["stretch"].get(key, 0)))

    def open_session(self, item):
        """The open session of the trace of item."""
        return self.s["traces"].setdefault(item or "", {"start": None, "end": None, "asks": [], "skills": []})

    def in_session(self, item, times):
        """Takes a child into the open session of its trace; the span identifier of that session."""
        key = item or ""
        entry = self.open_session(item)
        if entry["start"] is None or times[0] < entry["start"]:
            entry["start"] = times[0]
        if entry["end"] is None or times[1] > entry["end"]:
            entry["end"] = times[1]
        return self.session_span(key)

    def session_links(self, asks, dispatches):
        """The links of a session to the tool calls that sent its prompts: the dispatch to its agent
        that ran at the time of a prompt; of several, the one with its text, else the latest."""
        links, seen = [], set()
        for digest, when in asks:
            ran = [d for d in dispatches if d[0] == self.s["agent"] and d[2] <= when <= d[3]]
            if not ran:
                continue
            same = {d[5]: d for d in ran if d[1] == digest}
            chosen = next(iter(same.values())) if len(same) == 1 else max(ran, key=lambda d: d[2])
            if chosen[5] not in seen:
                seen.add(chosen[5])
                links.append({"trace_id": chosen[4], "span_id": chosen[5]})
        return links

    def close_sessions(self, dispatches):
        """One agent.session record per open trace; what the next turn opens has another stretch."""
        s = self.s
        for key in sorted(s["traces"]):
            entry = s["traces"][key]
            if entry["start"] is None:
                continue
            attrs = {}
            if s["conversation"]:
                attrs["gen_ai.conversation.id"] = s["conversation"]
            if key:
                attrs["factory.item.id"] = key
            attrs.update(self.agent_attrs())
            attrs["factory.scope"] = self.scope(key or None)
            if entry["skills"]:
                attrs["factory.skills.loaded"] = ",".join(entry["skills"])
            parent = item_span_id(self.ctx.round_id, key) if key else self.ctx.round_span
            self.add_nanos("agent.session", self.session_span(key), parent, key or None,
                           (entry["start"], entry["end"]), None, attrs, {},
                           self.session_links(entry["asks"], dispatches))
            s["stretch"][key] = s["stretch"].get(key, 0) + 1
        s["traces"] = {}

    def times(self, start, end):
        """(start, end) in integer nanoseconds, with the fallbacks of the design, or None."""
        if start is None:
            start = end
        if end is None:
            end = start
        if start is None:
            start = end = _dec(self.s["time"])
        if start is None:
            return None
        if start > end:
            start = end
        first, last = _time_ns(start), _time_ns(end)
        if first is None or last is None:
            return None
        return first, last

    def add(self, name, span_id, parent, item, start, end, status, attrs, content, links):
        """The span record with these Decimal times; (start, end) in nanoseconds, or None
        when no time is known and no record is made."""
        times = self.times(start, end)
        if times is not None:
            self.add_nanos(name, span_id, parent, item, times, status, attrs, content, links)
        return times

    def add_nanos(self, name, span_id, parent, item, times, status, attrs, content, links):
        """Every span of a session goes through here. One of an item gets the phase the item was
        in when the span started."""
        phase = self.ctx.phase_at(item, times[0]) if item else None
        if phase:
            attrs["factory.item.phase"] = phase
        content = {k: v for k, v in content.items() if v}
        for text in content.values():
            self.content += min(len(text.encode("utf-8", "replace")), MAX_TEXT)
        self.records.append({
            "kind": "span", "name": name, "item": item, "start": times[0], "end": times[1],
            "span_id": span_id, "parent_span_id": parent, "status": status, "status_message": None,
            "attrs": attrs, "content": content if self.ctx.full else {}, "links": links})

    def tokens(self, attrs, inp, out, read, write):
        attrs["gen_ai.usage.input_tokens"] = _tokens(inp) + _tokens(read) + _tokens(write)
        attrs["gen_ai.usage.output_tokens"] = _tokens(out)
        attrs["gen_ai.usage.cache_read.input_tokens"] = _tokens(read)
        attrs["gen_ai.usage.cache_creation.input_tokens"] = _tokens(write)

    def pi_cost(self, attrs, usage):
        cost = usage.get("cost")
        if isinstance(cost, dict):
            cost = cost.get("total")
        cost = _number(cost)
        if cost is not None:
            attrs["factory.cost.estimated_usd"] = Decimal(cost)

    def span_id(self, name, key):
        return sha("%s\0%s\0%s" % (name, self.session, key), 16)

    def emit_response(self, rid, attrs, start, end, item, source, scope, content, failure, skill=None):
        """A complete response: its gen_ai.chat record, and its turn, which opens. The span
        identifier of the agent.turn span that the turn will become. failure is that of
        model_failure; skill, the one its prompt loaded."""
        turn = self.span_id("agent.turn", rid)
        asked, self.s["asked"] = self.s["asked"], None
        if asked:       # the prompt this response answers goes into the open session of its trace
            asks = self.open_session(item)["asks"]
            asks.append(asked)
            del asks[:-MAX_ASKS]
        attrs.update(self.agent_attrs())
        attrs.update(self.item_attrs(item, source))
        attrs["factory.scope"] = scope
        if failure:
            attrs["error.type"] = failure[0]
        times = self.add("gen_ai.chat", self.span_id("gen_ai.chat", rid), turn, item, start, end,
                         "error" if failure else None, attrs, content, [])
        if times is not None and failure:
            self.records[-1]["status_message"] = failure[1]
        self.s["turn"] = {"id": rid, "span": turn, "item": item, "source": source, "scope": scope,
                          "start": times[0] if times else None, "end": times[1] if times else None,
                          "skills": [skill] if skill else []}
        return turn

    def widen_turn(self, span_id, times):
        """The open turn takes in the times of a child of its span."""
        turn = self.s["turn"]
        if turn is None or turn["span"] != span_id or times is None:
            return
        if turn["start"] is None or times[0] < turn["start"]:
            turn["start"] = times[0]
        if turn["end"] is None or times[1] > turn["end"]:
            turn["end"] = times[1]

    def complete_turn(self):
        """The agent.turn record of the open turn. A call of it without a result is dropped."""
        turn = self.s["turn"]
        if turn is None:
            return
        self.s["turn"] = None
        self.s["calls"] = [c for c in self.s["calls"] if c["parent"] != turn["span"]]
        if turn["start"] is None:
            return
        attrs = {}
        if self.s["conversation"]:
            attrs["gen_ai.conversation.id"] = self.s["conversation"]
        attrs.update(self.agent_attrs())
        attrs.update(self.item_attrs(turn["item"], turn["source"]))
        attrs["factory.scope"] = turn["scope"]
        if turn["skills"]:
            attrs["factory.skills.loaded"] = ",".join(turn["skills"])
        links = [{"trace_id": self.ctx.round_trace, "span_id": self.ctx.round_span}] if turn["item"] else []
        times = (turn["start"], turn["end"])
        self.add_nanos("agent.turn", turn["span"], self.in_session(turn["item"], times), turn["item"], times,
                       None, attrs, {}, links)
        _merged(self.open_session(turn["item"])["skills"], turn["skills"], MAX_SKILLS)

    def compaction(self, start, entry_id, usage, moment, before, after=None, duration=None):
        """The agent.compaction record of a compaction line: before and after are the sizes of
        the context in tokens, duration in milliseconds, each when the session records it."""
        item, source = self.choose(None)
        entry_id = entry_id or "@%d:%d" % (self.generation, start)
        attrs = {"gen_ai.operation.name": "compaction"}
        if self.s["conversation"]:
            attrs["gen_ai.conversation.id"] = self.s["conversation"]
        if self.s["cmodel"]:
            attrs["gen_ai.request.model"] = self.s["cmodel"]
        for key, value in (("before", before), ("after", after)):
            if _count(value) is not None:
                attrs["factory.compaction.tokens_" + key] = value
        if isinstance(usage, dict):
            self.tokens(attrs, usage.get("input"), usage.get("output"), usage.get("cacheRead"), usage.get("cacheWrite"))
            self.pi_cost(attrs, usage)
        attrs.update(self.agent_attrs())
        attrs.update(self.item_attrs(item, source))
        attrs["factory.scope"] = self.scope(item)
        end = moment if moment is not None else _dec(self.s["time"])
        begin = _dec(self.s["time"])        # the line before it
        if _count(duration) is not None and end is not None:
            begin = max(end - Decimal(duration) / 1000, Decimal(0))
        times = self.times(begin, end)
        if times is not None:
            self.add_nanos("agent.compaction", self.span_id("agent.compaction", entry_id),
                           self.in_session(item, times), item, times, None, attrs, {}, [])

    # ------------------------------------------------------------ tool calls

    def read_call(self, name, arguments):
        """What the cursor keeps of the arguments of a tool call: the dispatches of its command,
        from the folder the line that holds it ran in, and the kind of a shell tool call."""
        command = arguments.get("command") if isinstance(arguments, dict) else None
        shell = name == SHELL_TOOLS[self.kind]
        # one reading of the command serves everything; a command that nothing asks about is not read
        tokens = command_tokens(command) if shell or (isinstance(command, str) and "herdr" in command) else None
        return {"dispatch": dispatch_runs(tokens, self.s["cwd"]),
                "kind": command_kind(tokens) if shell else None,
                "skills": call_skills(self.kind, name, arguments, tokens)}

    def pending(self, call_id, name, parent, item, source, scope, when, line, reading):
        """A tool call whose result is not read yet, as the cursor keeps it."""
        return dict(reading, id=call_id, parent=parent, item=item, source=source, scope=scope,
                    name=name, start=_fmt(when), line=line)

    def pend(self, call):
        calls = self.s["calls"]
        calls[:] = [c for c in calls if c["id"] != call["id"]]
        calls.append(call)
        del calls[:-MAX_CALLS]

    def pop_call(self, call_id):
        calls = self.s["calls"]
        for index in range(len(calls) - 1, -1, -1):
            if calls[index]["id"] == call_id:
                return calls.pop(index)
        return None

    def reread(self, offset):
        """The JSON object of the complete line at offset, or None."""
        try:
            with open(self.path, "rb") as handle:
                handle.seek(offset)
                line = handle.readline()
        except OSError:
            return None
        if not line.endswith(b"\n"):
            return None
        return _parse_json(line)

    def call_arguments(self, call):
        if call["id"] in self.args:
            return self.args[call["id"]]
        obj = self.reread(call["line"])
        if obj is None:
            return None
        message = obj.get("message") if isinstance(obj.get("message"), dict) else {}
        if self.kind == "pi":
            if obj.get("type") != "message" or message.get("role") != "assistant":
                return None
            kinds, key = "toolCall", "arguments"
        else:
            if obj.get("type") != "assistant":
                return None
            kinds, key = "tool_use", "input"
        content = message.get("content")
        for part in content if isinstance(content, list) else []:
            if isinstance(part, dict) and part.get("type") == kinds and part.get("id") == call["id"]:
                return _dumps(part[key]) if key in part else None
        return None

    def prompt_text(self, offset):
        if offset in self.prompts:
            return self.prompts[offset]
        obj = self.reread(offset)
        if obj is None:
            return None
        if self.kind == "claude" and _queued_text(obj) is not None:
            return None if obj.get("isSidechain") is True else _queued_text(obj)
        message = obj.get("message") if isinstance(obj.get("message"), dict) else {}
        if self.kind == "pi":
            if obj.get("type") != "message" or message.get("role") != "user":
                return None
            return _text_parts(message.get("content"))
        content = message.get("content")
        if obj.get("type") != "user" or obj.get("isSidechain") is True:
            return None
        if isinstance(content, list) and any(isinstance(p, dict) and p.get("type") == "tool_result" for p in content):
            return None
        return _text_parts(content)

    def failure(self, name, content):
        """Why the call of this tool failed, from the content of its result."""
        return tool_failure(self.kind, name, _text_parts(content) or "", self.ctx.cleaner if self.ctx.full else None)

    def emit_call(self, call, end, failure, text, duration):
        """The agent.tool_call record of a call whose result is read; failure is None when it
        did not fail."""
        if self.kind == "pi":
            start = None
            if end is not None:
                start = max(end - Decimal(duration) / 1000, Decimal(0))
        else:
            start = _dec(call["start"])
        attrs = {"gen_ai.operation.name": "execute_tool", "gen_ai.tool.call.id": call["id"]}
        if call["name"]:
            attrs["gen_ai.tool.name"] = call["name"]
        attrs.update(self.agent_attrs())
        attrs.update(self.item_attrs(call["item"], call["source"]))
        attrs["factory.scope"] = call["scope"]
        if call["name"] == SHELL_TOOLS[self.kind]:
            attrs["factory.cmd.kind"] = call["kind"] or "other"     # None: saved by an earlier version
        if call["skills"]:
            attrs["factory.skill.name"] = call["skills"][0]
        if failure:
            attrs["error.type"] = failure["type"]
            attrs["factory.tool.timed_out"] = failure["type"] == "command_timeout"
            if failure["code"] is not None:
                attrs["process.exit_code"] = failure["code"]
        content = {}
        if self.ctx.full:
            content["gen_ai.tool.call.arguments"] = self.call_arguments(call)
            content["gen_ai.tool.call.result"] = text
        times = self.add("agent.tool_call", self.span_id("agent.tool_call", call["id"]), call["parent"],
                         call["item"], start, end, "error" if failure else None, attrs, content, [])
        if times is not None and failure:
            self.records[-1]["status_message"] = failure["message"]
        self.widen_turn(call["parent"], times)
        turn = self.s["turn"]
        if times is not None and turn is not None and turn["span"] == call["parent"]:
            _merged(turn["skills"], call["skills"], MAX_SKILLS)
        if times is not None and call["dispatch"]:
            record = self.records[-1]
            trace = trace_id(self.ctx.round_id, call["item"])
            record["dispatches"] = [[agent, digest, times[0], times[1], trace, record["span_id"]]
                                    for agent, digest in call["dispatch"]]
            self.ctx.dispatches.extend(record["dispatches"])

    # ------------------------------------------------------------ pi

    def pi_response(self, start, obj, message, moment):
        s = self.s
        rid = _name(obj.get("id")) or "@%d:%d" % (self.generation, start)
        content = message.get("content") if isinstance(message.get("content"), list) else []
        calls, names, thinking, texts = [], set(), [], []
        for part in content:
            if not isinstance(part, dict):
                continue
            kind = part.get("type")
            if kind == "toolCall" and _name(part.get("id")):
                text = _dumps(part["arguments"]) if "arguments" in part else None
                if text:
                    names.update(WORKTREE_PATH.findall(text))
                    if self.ctx.full:
                        self.args[part["id"]] = text[:MAX_KEPT]
                calls.append((part["id"], _name(part.get("name")), moment,
                              self.read_call(part.get("name"), part.get("arguments"))))
            elif self.ctx.full and kind == "thinking" and isinstance(part.get("thinking"), str):
                thinking.append(part["thinking"])
            elif self.ctx.full and kind == "text" and isinstance(part.get("text"), str):
                texts.append(part["text"])
        item, source = self.choose(names)
        usage = message.get("usage") if isinstance(message.get("usage"), dict) else {}
        attrs = {"gen_ai.operation.name": "chat"}
        provider = _name(message.get("provider")) or s["provider"]
        model = _name(message.get("model")) or s["model"]
        s["cmodel"] = model or s["cmodel"]
        if provider:
            attrs["gen_ai.provider.name"] = provider
        if model:
            attrs["gen_ai.request.model"] = model
        if _name(message.get("responseModel")):
            attrs["gen_ai.response.model"] = message["responseModel"]
        elif model:
            attrs["gen_ai.response.model"] = model
            attrs["factory.model.inferred"] = True
        if _name(message.get("responseId")):
            attrs["gen_ai.response.id"] = message["responseId"]
        if s["conversation"]:
            attrs["gen_ai.conversation.id"] = s["conversation"]
        self.tokens(attrs, usage.get("input"), usage.get("output"), usage.get("cacheRead"), usage.get("cacheWrite"))
        self.pi_cost(attrs, usage)
        begin = _ms_seconds(message.get("timestamp"))
        if begin is None:
            begin = moment if moment is not None else _dec(s["time"])
        duration = _count(message.get("durationMs"))
        duration = duration if duration is not None and duration >= 0 else 0
        end = begin + Decimal(duration) / 1000 if begin is not None else None
        content_texts = self.turn_content(s["prompt"], thinking, texts)
        skill = s["skill"]
        s["prompt"] = None
        s["skill"] = None
        scope = self.scope(item, names)
        failure = model_failure(message.get("stopReason"), usage.get("output"), _name(message.get("responseId")),
                                message.get("errorMessage"), self.ctx.cleaner if self.ctx.full else None)
        span_id = self.emit_response(rid, attrs, begin, end, item, source, scope, content_texts, failure, skill)
        for call_id, name, when, reading in calls:
            self.pend(self.pending(call_id, name, span_id, item, source, scope,
                                   when if when is not None else _dec(s["time"]), start, reading))

    def turn_content(self, prompt, thinking, texts):
        if not self.ctx.full:
            return {}
        return {"factory.prompt": self.prompt_text(prompt) if prompt is not None else None,
                "factory.thinking": "\n".join(thinking), "factory.completion": "\n".join(texts)}

    def pi_result(self, message, moment):
        self.s["prompt"] = None
        self.s["skill"] = None
        call = self.pop_call(message.get("toolCallId"))
        if call is None:
            return
        end = _ms_seconds(message.get("timestamp"))
        if end is None:
            end = moment if moment is not None else _dec(self.s["time"])
        duration = _count(message.get("durationMs"))
        duration = duration if duration is not None and duration >= 0 else 0
        text = _text_parts(message.get("content")) if self.ctx.full else None
        failure = self.failure(call["name"], message.get("content")) if message.get("isError") is True else None
        self.emit_call(call, end, failure, (text or "")[:MAX_KEPT], duration)

    # ------------------------------------------------------------ Claude Code

    def claude_part(self, start, message, moment):
        model = message.get("model")
        if isinstance(model, str) and model.startswith("<"):
            return
        s, held, last = self.s, self.held, self.s["last"]
        mid = _name(message.get("id"))
        if mid and last and last["id"] == mid and not (held and held["id"] == mid):
            self.late_part(start, message, moment)
            return
        if not (held and mid and held["id"] == mid):
            self.take_queued()
            self.finalize_held()
            self.complete_turn()
            self.checkpoint = (start, _copy_session(s), len(self.records))
            prompt, s["prompt"] = s["prompt"], None
            begin = _dec(s["time"])
            self.held = {"id": mid, "first": start, "begin": begin if begin is not None else moment,
                         "end": None, "usage": None, "model": None, "calls": [], "results": {}, "names": set(),
                         "thinking": [], "texts": [], "prompt": prompt}
            # known from its first line: a compact_boundary may come while the response is held
            s["cmodel"] = _name(model) or s["cmodel"]
        held = self.held
        content = message.get("content")
        if isinstance(content, str):
            content = [{"type": "text", "text": content}]
        for part in content if isinstance(content, list) else []:
            if not isinstance(part, dict):
                continue
            kind = part.get("type")
            if kind == "tool_use" and _name(part.get("id")):
                if all(c[0] != part["id"] for c in held["calls"]):
                    held["calls"].append((part["id"], _name(part.get("name")),
                                          moment if moment is not None else _dec(s["time"]), start,
                                          self.read_call(part.get("name"), part.get("input"))))
                text = _dumps(part["input"]) if "input" in part else None
                if text:
                    held["names"].update(WORKTREE_PATH.findall(text))
                    if self.ctx.full:
                        self.args[part["id"]] = text[:MAX_KEPT]
            elif self.ctx.full and kind == "thinking" and isinstance(part.get("thinking"), str):
                held["thinking"].append(part["thinking"])
            elif self.ctx.full and kind == "text" and isinstance(part.get("text"), str):
                held["texts"].append(part["text"])
        held["usage"] = message.get("usage") if isinstance(message.get("usage"), dict) else {}
        held["model"] = _name(message.get("model")) or held["model"]
        if moment is not None:
            held["end"] = moment

    def late_part(self, start, message, moment):
        s, last = self.s, self.s["last"]
        if s["turn"] is None or s["turn"]["span"] != last["span"]:
            return
        content = message.get("content")
        for part in content if isinstance(content, list) else []:
            if isinstance(part, dict) and part.get("type") == "tool_use" and _name(part.get("id")):
                text = _dumps(part["input"]) if "input" in part else None
                if text and self.ctx.full:
                    self.args[part["id"]] = text[:MAX_KEPT]
                self.pend(self.pending(part["id"], _name(part.get("name")), last["span"], last["item"],
                                       last["source"], s["turn"]["scope"],
                                       moment if moment is not None else _dec(s["time"]), start,
                                       self.read_call(part.get("name"), part.get("input"))))

    def claude_result(self, part, moment):
        call_id = part.get("tool_use_id")
        text = None
        if self.ctx.full:
            text = (_text_parts(part.get("content")) or "")[:MAX_KEPT]
        end = moment if moment is not None else _dec(self.s["time"])

        def failure(name):
            return self.failure(name, part.get("content")) if part.get("is_error") is True else None

        held = self.held
        waiting = next((c for c in held["calls"] if c[0] == call_id), None) if held is not None else None
        if waiting is not None:
            held["results"].setdefault(call_id, (end, failure(waiting[1]), text))
            return
        call = self.pop_call(call_id)
        if call is not None:
            self.emit_call(call, end, failure(call["name"]), text, 0)

    def finalize_held(self):
        """The response that was held is complete: its records, its pending calls, `last`."""
        held, s = self.held, self.s
        if held is None:
            return
        self.held = None
        rid = held["id"] or "@%d:%d" % (self.generation, held["first"])
        item, source = self.choose(held["names"])
        usage = held["usage"] or {}
        attrs = {"gen_ai.operation.name": "chat", "gen_ai.provider.name": "anthropic"}
        if held["model"]:
            attrs["gen_ai.request.model"] = held["model"]
            attrs["gen_ai.response.model"] = held["model"]
        if held["id"]:
            attrs["gen_ai.response.id"] = held["id"]
        if s["conversation"]:
            attrs["gen_ai.conversation.id"] = s["conversation"]
        self.tokens(attrs, usage.get("input_tokens"), usage.get("output_tokens"),
                    usage.get("cache_read_input_tokens"), usage.get("cache_creation_input_tokens"))
        texts = self.turn_content(held["prompt"], held["thinking"], held["texts"])
        end = held["end"] if held["end"] is not None else held["begin"]
        scope = self.scope(item, held["names"])
        failure = model_failure(None, usage.get("output_tokens"), held["id"], None, None)
        span_id = self.emit_response(rid, attrs, held["begin"], end, item, source, scope, texts, failure)
        for call_id, name, when, line, reading in held["calls"]:
            call = self.pending(call_id, name, span_id, item, source, scope, when, line, reading)
            if call_id in held["results"]:
                result = held["results"][call_id]
                self.emit_call(call, result[0], result[1], result[2], 0)
            else:
                self.pend(call)
        s["last"] = {"id": held["id"], "span": span_id, "item": item, "source": source} if held["id"] else None
