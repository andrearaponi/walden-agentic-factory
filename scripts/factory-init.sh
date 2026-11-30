#!/usr/bin/env bash
# factory-init.sh — create a factory folder from the skill's templates, alone or with the
# factory of a product laid over them.
#
#   factory-init.sh <factory-dir> [--name "<round name>"] [--prefix <agent-prefix>] [--update-scripts]
#   factory-init.sh <factory-dir> --product <product-dir> [--name ...] [--prefix ...] [--as-it-is] [--with-open-rounds]
#   factory-init.sh --new-product <product-dir> [--from <factory-dir> [--take <path>]...]
#   factory-init.sh --take <path> [--take <path>]... --from <factory-dir> --product <product-dir>
#   factory-init.sh --update-product <product-dir>
#
# Creates <factory-dir> with PLAN.md, RETRO.md, team.tsv, factory.env, roles/, board/,
# hooks/, checks/ and skills/ from assets/factory, and bin/ with the runtime scripts. In the
# copied files {{FACTORY}} becomes the folder's absolute path, {{NAME}} the round's name, and
# {{PREFIX}} the prefix of the agent names followed by a hyphen.
#
# --prefix names this factory's agents <prefix>-orchestrator, <prefix>-spec and so on.
# Agent names are unique in a Herdr session, so every factory on a machine needs its own:
# choose it in the setup interview, after `herdr agent list`. Lowercase letters, digits and
# hyphens, starting with a letter, 12 characters at most. Without it the names are plain,
# which is fine for the only factory of a session.
#
# Nothing that exists is overwritten; --update-scripts refreshes bin/ only.
#
# The factory of a product is a folder that lasts from round to round: the way of working on
# that product, which its retrospectives change and its people share. --new-product makes
# one, with factory/PLAN.md and factory/team.tsv taken from the templates.
#
# --from makes it out of the factory folder of a round, which is read and never changed:
# the plan with the goal and the queue of the template again, the team, and what the round
# has and the skill has not. The placeholders are put back where the round had filled them.
# It lists what it leaves: a template that the round has otherwise than the skill, which is
# a change of the product or the skill's own change since. --take takes a file of the
# folder by its path, then or later. scripts/factory-adopt.py does both, and says more.
#
# With --product, the factory folder of a round is made from the two. A file of the
# product's factory/ takes the place of the template that has its path, and a file with a
# path of its own is added: a hook, a check, a script in bin/, a document. A script of the
# skill cannot be replaced that way. The folder of a round stays outside the product's.
#
# .skeleton/ in the product keeps the template that each of its files was taken from. When
# the skill has changed a template since, the round is refused: --update-product brings the
# change into the product's file with a three-way merge, for the operator to read and
# commit. Where the skill and the product changed the same lines it leaves the markers of a
# conflict and ends with status 1, and a round is refused on a file that has them.
# --as-it-is starts the round on the product's files as they are.
#
# A round that starts from a product is noted in the product's .open-rounds, which is of
# this machine and never committed, until its bin/close.sh has kept what stays of it. While
# one is open another is refused, unless it is started --with-open-rounds: a round that is
# left open is a retrospective that nobody runs. A round takes a folder of its own, and a
# name that no round kept in the product has: a closed folder and a used name are refused.
set -euo pipefail

SKILL=$(cd "$(dirname "$0")/.." && pwd)
TEMPLATES="$SKILL/assets/factory"
usage() { awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"; }
die() { echo "factory-init: $*" >&2; exit 1; }
# marked <file>: it has the markers that a merge leaves around a conflict.
marked() { LC_ALL=C grep -I -q -E '^(<<<<<<<|>>>>>>>) ' "$1" 2> /dev/null; }

DIR=""; NAME=""; PREFIX=""; UPDATE=0; PRODUCT=""; AS_IT_IS=0; WITH_OPEN=0; FROM=""; TAKE=(); MODE=round
while [ $# -gt 0 ]; do
  case "$1" in
    --name) NAME=${2:?--name needs a value}; shift 2 ;;
    --prefix) PREFIX=${2?--prefix needs a value}; shift 2 ;;
    --update-scripts) UPDATE=1; shift ;;
    --product) PRODUCT=${2:?--product needs the folder of the factory of a product}; shift 2 ;;
    --as-it-is) AS_IT_IS=1; shift ;;
    --with-open-rounds) WITH_OPEN=1; shift ;;
    --from) FROM=${2:?--from needs the factory folder of a round}; shift 2 ;;
    --take) TAKE+=("${2:?--take needs the path of a file in the folder of the round}"); shift 2 ;;
    --new-product) MODE=new-product; PRODUCT=${2:?--new-product needs a folder}; shift 2 ;;
    --update-product) MODE=update-product; PRODUCT=${2:?--update-product needs the folder of the factory of a product}; shift 2 ;;
    -h|--help) usage; exit 0 ;;
    -*) echo "factory-init: unknown option $1" >&2; exit 2 ;;
    *)
      if [ -n "$DIR" ]; then echo "factory-init: give one directory" >&2; exit 2; fi
      DIR=$1; shift ;;
  esac
done

if [ "$MODE" = round ] && [ ${#TAKE[@]} -gt 0 ]; then MODE=take; fi
if [ -n "$FROM" ] && [ "$MODE" != new-product ] && [ "$MODE" != take ]; then
  echo "factory-init: --from goes with --new-product, or with --take and --product" >&2; exit 2
fi
if [ ${#TAKE[@]} -gt 0 ] && [ -z "$FROM" ]; then
  echo "factory-init: --take needs --from, the factory folder of the round that has the file" >&2; exit 2
fi
if [ "$MODE" = take ] && { [ -z "$PRODUCT" ] || [ -n "$DIR" ]; }; then
  echo "factory-init: --take needs --product, the factory of the product that takes the file, and no other folder" >&2; exit 2
fi
if [ -n "$FROM" ]; then
  if [ ! -d "$FROM" ]; then die "$FROM is not a folder: --from takes the factory folder of a round"; fi
  FROM=$(cd "$FROM" && pwd)
fi
# adopt [--new]: scripts/factory-adopt.py on the folder of --from, for the product.
adopt() {
  local args=() path
  if ! command -v python3 > /dev/null 2>&1; then die "no python3 in PATH: it reads the folder of the round"; fi
  for path in ${TAKE[@]+"${TAKE[@]}"}; do args+=(--take "$path"); done
  python3 "$SKILL/scripts/factory-adopt.py" "$SKILL" "$FROM" "$PRODUCT" "$@" ${args[@]+"${args[@]}"}
}

# --- The factory of a product: a new one -----------------------------------------------------

if [ "$MODE" = new-product ]; then
  if [ -n "$DIR" ]; then echo "factory-init: --new-product takes the folder of the product, and no other" >&2; exit 2; fi
  if [ -e "$PRODUCT/factory" ]; then die "$PRODUCT already has a factory/: it is the factory of a product"; fi
  made=0; if [ ! -e "$PRODUCT" ]; then made=1; fi
  mkdir -p "$PRODUCT"
  PRODUCT=$(cd "$PRODUCT" && pwd)
  if [ -n "$FROM" ]; then
    # The folder of a round is temporary, and a product lasts: one is not made inside the other.
    case "$(cd "$PRODUCT" && pwd -P)/" in
      "$(cd "$FROM" && pwd -P)"/*)
        if [ "$made" = 1 ]; then rmdir "$PRODUCT" 2> /dev/null || true; fi
        die "$PRODUCT is inside the folder of the round: the factory of a product lasts, and that folder does not"
        ;;
    esac
    # It writes nothing when it refuses, and it has said why.
    if ! report=$(adopt --new); then
      if [ "$made" = 1 ]; then rmdir "$PRODUCT" 2> /dev/null || true; fi
      exit 1
    fi
    mkdir -p "$PRODUCT/factory" "$PRODUCT/.skeleton" "$PRODUCT/rounds"
  else
    mkdir -p "$PRODUCT/factory" "$PRODUCT/.skeleton" "$PRODUCT/rounds"
    for rel in PLAN.md team.tsv; do
      cp "$TEMPLATES/$rel" "$PRODUCT/factory/$rel"
      cp "$TEMPLATES/$rel" "$PRODUCT/.skeleton/$rel"
    done
  fi
  for rel in README.md LESSONS.md; do
    if [ ! -e "$PRODUCT/$rel" ]; then cp "$SKILL/assets/product/$rel" "$PRODUCT/$rel"; fi
  done
  if [ ! -e "$PRODUCT/.gitignore" ]; then
    printf '%s\n' "# Yours and your machine's: never committed." "local.env" ".open-rounds" > "$PRODUCT/.gitignore"
  fi
  if [ -n "$FROM" ]; then
    cat <<EOF
factory-init: $PRODUCT is the factory of a product, made out of $FROM
$report
  README.md says what goes where
Next:
  1. read factory/PLAN.md and what else was taken: what was of one round, or of one machine, is yours to take out;
  2. make the folder a repository of its own, so that its changes have a history and its people share it;
  3. start a round: $0 <work-folder> --product $PRODUCT --name "<round>" --prefix <prefix>
EOF
    exit 0
  fi
  cat <<EOF
factory-init: $PRODUCT is the factory of a product
  factory/PLAN.md and factory/team.tsv are the templates of the skill: fill what lasts
  from round to round, and leave the goal and the queue to each round
  README.md says what goes where
Next:
  1. make it a repository of its own, so that its changes have a history and its people share it;
  2. start a round: $0 <work-folder> --product $PRODUCT --name "<round>" --prefix <prefix>
EOF
  exit 0
fi

if [ -n "$PRODUCT" ]; then
  if [ ! -d "$PRODUCT/factory" ]; then
    die "$PRODUCT is not the factory of a product: it has no factory/. --new-product makes one"
  fi
  PRODUCT=$(cd "$PRODUCT" && pwd)
fi

# --- The factory of a product: a file of a round ---------------------------------------------

if [ "$MODE" = take ]; then
  report=$(adopt) || exit 1
  echo "factory-init: $PRODUCT"
  printf '%s\n' "$report"
  echo "Read what was taken, and commit it with the operator's OK."
  exit 0
fi

# --- The factory of a product: what the skill changed since ----------------------------------

if [ "$MODE" = update-product ]; then
  if [ -n "$DIR" ]; then echo "factory-init: --update-product takes the folder of the product, and no other" >&2; exit 2; fi
  if ! command -v git > /dev/null 2>&1; then die "no git in PATH: the merge is git's"; fi
  merged=""; conflicts=""; recorded=""; pending=""; current=0
  while IFS= read -r -d '' own; do
    rel=${own#"$PRODUCT/factory/"}
    src="$TEMPLATES/$rel"; base="$PRODUCT/.skeleton/$rel"
    if [ ! -f "$src" ]; then continue; fi  # a file of the product's own: the skill has none to merge
    # A conflict of an earlier update that nobody decided: nothing is merged on top of it.
    if marked "$own"; then pending="$pending factory/$rel"; continue; fi
    if [ ! -f "$base" ]; then
      # Seen for the first time: the product's file is taken as made from the template of now.
      mkdir -p "$(dirname "$base")"; cp "$src" "$base"; recorded="$recorded factory/$rel"; continue
    fi
    if cmp -s "$base" "$src"; then current=$((current + 1)); continue; fi
    count=0
    git merge-file -L "this product" -L "the skill, when the product took it" -L "the skill, now" \
      "$own" "$base" "$src" > /dev/null 2>&1 || count=$?
    if [ "$count" -ge 128 ]; then die "factory/$rel could not be merged: git merge-file failed"; fi
    cp "$src" "$base"
    if [ "$count" -gt 0 ]; then conflicts="$conflicts factory/$rel"; else merged="$merged factory/$rel"; fi
  done < <(find "$PRODUCT/factory" -type f -print0)
  echo "factory-init: $PRODUCT"
  echo "  up to date with the skill: $current file(s)"
  if [ -n "$recorded" ]; then echo "  seen for the first time, taken as made from the template of now:$recorded"; fi
  if [ -n "$merged" ]; then echo "  the skill's changes are in:$merged. Read what changed, and commit"; fi
  if [ -n "$conflicts" ]; then
    echo "  CONFLICT in:$conflicts. The skill and the product changed the same lines: decide between the markers, remove them, and commit. A round is refused until then"
  fi
  if [ -n "$pending" ]; then
    echo "  STILL IN CONFLICT:$pending. The markers of an earlier update are there: decide between them, remove them, and commit. Nothing was merged into these files"
  fi
  if [ -n "$conflicts$pending" ]; then exit 1; fi
  exit 0
fi

# --- A factory folder ---------------------------------------------------------------------------

if [ -z "$DIR" ]; then
  echo "usage: factory-init.sh <factory-dir> [--name NAME] [--prefix PREFIX] [--update-scripts] [--product DIR]" >&2
  exit 2
fi
# In most locales [a-z] also matches capitals and accented letters: check in the C locale.
valid_prefix() { ( LC_ALL=C; case "$1" in *[!a-z0-9-]*|[!a-z]*|*-) exit 1 ;; esac; exit 0 ); }
if [ -n "$PREFIX" ]; then
  if ! valid_prefix "$PREFIX"; then
    echo "factory-init: the prefix takes lowercase letters, digits and hyphens, starts with a letter and does not end with a hyphen" >&2
    exit 2
  fi
  if [ ${#PREFIX} -gt 12 ]; then
    echo "factory-init: the prefix is 12 characters at most (Herdr names are 32 at most)" >&2
    exit 2
  fi
  PREFIX="$PREFIX-"
fi

# What the product would bring is checked before anything is made.
if [ -n "$PRODUCT" ]; then
  stale=""; unresolved=""; shadows=""
  while IFS= read -r -d '' own; do
    rel=${own#"$PRODUCT/factory/"}
    case "$rel" in
      bin/*) if [ -e "$SKILL/scripts/${rel#bin/}" ]; then shadows="$shadows factory/$rel"; fi ;;
    esac
    if marked "$own"; then unresolved="$unresolved factory/$rel"; fi
    src="$TEMPLATES/$rel"; base="$PRODUCT/.skeleton/$rel"
    if [ -f "$src" ] && [ -f "$base" ] && ! cmp -s "$base" "$src"; then stale="$stale factory/$rel"; fi
  done < <(find "$PRODUCT/factory" -type f -print0)
  if [ -n "$shadows" ]; then
    die "the product has$shadows: a script of the skill is not replaced by a product. Give it a name of its own, or propose the change to the skill"
  fi
  if [ -n "$unresolved" ]; then
    die "these files of the product still have the markers of a conflict:$unresolved. Decide, remove the markers and commit, then start the round"
  fi
  if [ -n "$stale" ] && [ "$AS_IT_IS" = 0 ]; then
    die "the skill changed these templates since the product took them:$stale. Run $0 --update-product $PRODUCT and read what it brings in, or start this round with --as-it-is"
  fi
  # A folder that bin/close.sh closed is the record of that round: its board, its plan and
  # its numbers. One product ran four rounds in one folder, and they could not be told apart.
  if [ -e "$DIR/state/closed" ]; then
    die "$DIR is the folder of a round that was closed ($(sed -n 's/^closed: //p' "$DIR/state/closed" | head -n 1)): a new round takes a folder of its own. To go on with that round instead, remove $DIR/state/closed and run this again"
  fi
  # A round of this product that was started on this machine and never closed.
  open=""
  if [ -f "$PRODUCT/.open-rounds" ] && [ "$WITH_OPEN" = 0 ]; then
    here=""; if [ -d "$DIR" ]; then here=$(cd "$DIR" && pwd); fi
    while IFS=$'\t' read -r folder round _; do
      if [ -n "$folder" ] && [ -d "$folder" ] && [ ! -e "$folder/state/closed" ] && [ "$folder" != "$here" ]; then
        open="$open \"$round\" in $folder;"
      fi
    done < "$PRODUCT/.open-rounds"
  fi
  if [ -n "$open" ]; then
    die "a round of this product is not closed:$open run its bin/close.sh, which keeps what stays of it, or start this one with --with-open-rounds"
  fi
fi

made=0; if [ ! -e "$DIR" ]; then made=1; fi
mkdir -p "$DIR"
DIR=$(cd "$DIR" && pwd)
if [ -n "$PRODUCT" ]; then
  case "$(cd "$DIR" && pwd -P)/" in
    "$(cd "$PRODUCT" && pwd -P)"/*)
      if [ "$made" = 1 ]; then rmdir "$DIR" 2> /dev/null || true; fi
      die "$DIR is inside the factory of the product: a round works in a folder of its own, outside every repository"
      ;;
  esac
fi
if [ -z "$NAME" ]; then NAME=$(basename "$DIR"); fi
# What stays of a round is kept in the product under its name: bin/close.sh makes the same
# name of a folder out of it. The product is shared, so the name may be somebody else's.
if [ -n "$PRODUCT" ] && [ ! -e "$DIR/state/origin" ]; then
  slug=$(printf '%s' "$NAME" | tr '[:upper:]' '[:lower:]' | LC_ALL=C sed -E 's/[^a-z0-9._-]+/-/g; s/^-+//; s/-+$//')
  why=""
  if [ -z "$slug" ]; then
    why="the name of the round, \"$NAME\", has no letter or digit: what stays of the round is kept in the product under its name"
  elif [ -n "$(find "$PRODUCT/rounds/$slug" -mindepth 1 -maxdepth 1 2> /dev/null | head -n 1)" ]; then
    why="the product already keeps a round with the name \"$NAME\", in rounds/$slug: give this round a name of its own with --name"
  fi
  if [ -n "$why" ]; then
    if [ "$made" = 1 ]; then rmdir "$DIR" 2> /dev/null || true; fi
    die "$why"
  fi
fi
mkdir -p "$DIR/board" "$DIR/roles" "$DIR/hooks" "$DIR/bin" "$DIR/state" "$DIR/wt" "$DIR/tools" "$DIR/tmp"

# Escape what sed would read as syntax in the replacement.
esc() { printf '%s' "$1" | sed 's/[&|\\]/\\&/g'; }
dir_e=$(esc "$DIR"); name_e=$(esc "$NAME")
# put <source> <destination>: the file with the three placeholders filled. What is not text
# is copied as it is, and a file that can be run stays one.
put() {
  if [ ! -s "$1" ] || LC_ALL=C grep -I -q . "$1" 2> /dev/null; then
    sed -e "s|{{FACTORY}}|$dir_e|g" -e "s|{{NAME}}|$name_e|g" -e "s|{{PREFIX}}|$PREFIX|g" "$1" > "$2"
  else
    cp "$1" "$2"
  fi
  if [ -x "$1" ]; then chmod +x "$2"; fi
}

created=0; kept=0; taken=0; added=0
while IFS= read -r -d '' src; do
  rel=${src#"$TEMPLATES/"}
  dst="$DIR/$rel"
  if [ -e "$dst" ]; then kept=$((kept + 1)); continue; fi
  if [ -n "$PRODUCT" ] && [ -f "$PRODUCT/factory/$rel" ]; then src="$PRODUCT/factory/$rel"; taken=$((taken + 1)); fi
  mkdir -p "$(dirname "$dst")"
  put "$src" "$dst"
  created=$((created + 1))
done < <(find "$TEMPLATES" -type f -print0)

if [ -n "$PRODUCT" ]; then
  while IFS= read -r -d '' src; do
    rel=${src#"$PRODUCT/factory/"}
    if [ -f "$TEMPLATES/$rel" ]; then continue; fi  # it took the place of a template, above
    dst="$DIR/$rel"
    if [ -e "$dst" ]; then kept=$((kept + 1)); continue; fi
    mkdir -p "$(dirname "$dst")"
    put "$src" "$dst"
    added=$((added + 1))
  done < <(find "$PRODUCT/factory" -type f -print0)
  # Where this folder came from: the closing of the round, and whoever asks, reads it.
  if [ ! -e "$DIR/state/origin" ]; then
    version=$(sed -n 's/^  version: *"\([0-9][0-9.]*\)" *$/\1/p' "$SKILL/SKILL.md" | head -n 1)
    commit=$(git -C "$PRODUCT" rev-parse --short HEAD 2> /dev/null || echo "not a repository")
    if [ -n "$(git -C "$PRODUCT" status --porcelain 2> /dev/null)" ]; then commit="$commit, with changes that are not committed"; fi
    printf '%s\n' "skill: ${version:-unknown}" "product: $PRODUCT" "product-commit: $commit" \
      "made: $(date '+%Y-%m-%d %H:%M')" > "$DIR/state/origin"
  fi
  # The product remembers, on this machine, that this round is open: bin/close.sh takes the line out.
  if ! awk -F'\t' -v dir="$DIR" '$1 == dir { found = 1 } END { exit found ? 0 : 1 }' "$PRODUCT/.open-rounds" 2> /dev/null; then
    printf '%s\t%s\t%s\n' "$DIR" "$NAME" "$(date '+%Y-%m-%d %H:%M')" >> "$PRODUCT/.open-rounds"
  fi
fi

scripts=0
for src in "$SKILL"/scripts/*; do
  base=$(basename "$src")
  # factory-init.sh and factory-adopt.py make factories: they are not the scripts of a round.
  case "$base" in factory-*) continue ;; esac
  dst="$DIR/bin/$base"
  if [ -e "$dst" ] && [ "$UPDATE" = 0 ]; then continue; fi
  cp "$src" "$dst"
  chmod +x "$dst"
  scripts=$((scripts + 1))
done

echo "factory-init: $DIR"
echo "  templates: $created created, $kept already there"
if [ -n "$PRODUCT" ]; then
  echo "  product:   $PRODUCT: $taken of its files in place of the skill's, $added of its own"
fi
cat <<EOF
  scripts:   $scripts copied to bin/
  agents:    ${PREFIX}orchestrator, ${PREFIX}spec, ${PREFIX}implementer, … (see team.tsv)
Next:
  1. fill PLAN.md, team.tsv and factory.env from the interview;
  2. bin/worktree.sh main <repo> <checkout>   for every repository of the round;
  3. bin/agents.py up --dry-run, then bin/agents.py up: the team in a new Herdr tab.
EOF
