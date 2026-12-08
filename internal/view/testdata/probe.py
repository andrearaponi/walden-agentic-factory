"""Call one of the readers of the telemetry and print its result as JSON.

  python3 -B probe.py <factory>/bin <function> [<argument>...]

The argument is a file of the factory, but for board_files (an item) and item_of
(paths). read_items takes none.
"""
import json
import os
import sys


def plain(value):
    if isinstance(value, (set, frozenset)):
        return sorted(value)
    raise TypeError(value)


def main(bin_dir, name, arguments):
    sys.path.insert(0, bin_dir)
    # telemetry_core takes the factory from the script that was run: make that one
    # of the factory's bin/.
    sys.modules["__main__"].__file__ = os.path.join(bin_dir, "probe.py")
    import telemetry_board
    if name == "board_files":
        result = [os.path.basename(path) for path in telemetry_board.board_files(arguments[0])]
    elif name == "item_of":
        import telemetry_emit
        result = [telemetry_emit.item_of(path) for path in arguments]
    elif name == "read_items":
        import telemetry_session
        result = telemetry_session.read_items()
    else:
        lines = telemetry_board.read_lines(arguments[0])
        if name in ("read_questions", "read_decisions"):
            lines = telemetry_board.board_sections(lines)
        result = getattr(telemetry_board, name)(lines)
    print(json.dumps(result, default=plain))


if __name__ == "__main__":
    main(sys.argv[1], sys.argv[2], sys.argv[3:])
