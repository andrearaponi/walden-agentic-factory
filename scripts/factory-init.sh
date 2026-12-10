#!/usr/bin/env bash
# factory-init.sh — create a factory folder from the skill's templates, alone or with the
# factory of a product laid over them.
#
#   factory-init.sh <factory-dir> [--name "<round name>"] [--prefix <agent-prefix>] [--update-scripts]
#   factory-init.sh <factory-dir> --product <product-dir> [--name ...] [--prefix ...] [--as-it-is] [--with-open-rounds]
#   factory-init.sh --new-product <product-dir> [--from <factory-dir> [--take <path>]...]
#   factory-init.sh --take <path> [--take <path>]... [--update] --from <factory-dir> --product <product-dir>
#   factory-init.sh --update-product <product-dir>
#
# Creates <factory-dir> with PLAN.md, RETRO.md, team.tsv, factory.env, roles/, board/,
# hooks/, checks/ and skills/ from assets/factory, and bin/ with the runtime scripts and the
# factory command, bin/factory. install.sh builds that command into the skill it installs. A
# skill that has its source, such as a clone, builds it here with go. In the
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
# --as-it-is starts the round on the product's files as they are. The update changes files
# in place, so it wants the product in a git repository, with nothing uncommitted in
# factory/ and .skeleton/: git is what shows the change, and takes it back.
#
# .skeleton/.seen has every template that a file of the product was taken from or brought up
# to. A skill whose template is one of those, and not the last, is older than the product:
# it merges nothing, and a round from it is refused unless it is told --as-it-is. Two people
# with two versions of the skill would otherwise take each other's update back.
#
# The files of a product are files: a link in factory/ is refused.
#
# A round that starts from a product is noted in the product's .open-rounds, which is of
# this machine and never committed, until its bin/factory close has kept what stays of it. While
# one is open another is refused, unless it is started --with-open-rounds: a round that is
# left open is a retrospective that nobody runs. A round takes a folder of its own, and a
# name that no round kept in the product has: a closed folder and a used name are refused.
set -euo pipefail

SKILL=$(cd "$(dirname "$0")/.." && pwd)
TEMPLATES="$SKILL/assets/factory"
usage() { awk 'NR > 1 && /^#/ { sub(/^# ?/, ""); print; next } NR > 1 { exit }' "$0"; }
die() { echo "factory-init: $*" >&2; exit 1; }
# marked <file>: it has the markers that a merge leaves around a conflict.
marked() { LC_ALL=C grep -I -q -E '^(<<<<<<<|>>>>>>>)( |$)|^=======$' "$1" 2> /dev/null; }
# The templates that a file of the product was taken from or brought up to, by their hash:
# seen <path in factory/> <a template> says whether the product has had that one.
seen() { grep -q -x -F -- "$(git hash-object --no-filters -- "$2")  $1" "$PRODUCT/.skeleton/.seen" 2> /dev/null; }
note_seen() { if ! seen "$1" "$2"; then printf '%s  %s\n' "$(git hash-object --no-filters -- "$2")" "$1" >> "$PRODUCT/.skeleton/.seen"; fi; }
# note_bases: every template that .skeleton/ keeps is one that the product has seen.
note_bases() {
  local base
  while IFS= read -r -d '' base; do
    if [ "$base" != "$PRODUCT/.skeleton/.seen" ]; then note_seen "${base#"$PRODUCT/.skeleton/"}" "$base"; fi
  done < <(find "$PRODUCT/.skeleton" -type f -print0)
}
# product_pages: what a product has next to factory/, without writing over what is there.
product_pages() {
  local rel line
  for rel in README.md LESSONS.md; do
    if [ ! -e "$PRODUCT/$rel" ]; then cp "$SKILL/assets/product/$rel" "$PRODUCT/$rel"; fi
  done
  # Yours and your machine's are never committed, and two people add to .seen at once.
  if [ ! -e "$PRODUCT/.gitignore" ]; then printf '%s\n' "# Yours and your machine's: never committed." > "$PRODUCT/.gitignore"; fi
  for line in "local.env" ".open-rounds"; do
    if ! grep -q -x -F -- "$line" "$PRODUCT/.gitignore" 2> /dev/null; then
      if [ -s "$PRODUCT/.gitignore" ] && [ -n "$(tail -c 1 "$PRODUCT/.gitignore")" ]; then echo >> "$PRODUCT/.gitignore"; fi
      printf '%s\n' "$line" >> "$PRODUCT/.gitignore"
    fi
  done
  if ! grep -q -F -- ".skeleton/.seen merge=union" "$PRODUCT/.gitattributes" 2> /dev/null; then
    if [ -s "$PRODUCT/.gitattributes" ] && [ -n "$(tail -c 1 "$PRODUCT/.gitattributes")" ]; then echo >> "$PRODUCT/.gitattributes"; fi
    printf '%s\n' ".skeleton/.seen merge=union" >> "$PRODUCT/.gitattributes"
  fi
  note_bases
}

DIR=""; NAME=""; PREFIX=""; UPDATE=0; PRODUCT=""; PRODUCTS=0; AS_IT_IS=0; WITH_OPEN=0; FROM=""; TAKE=(); TAKE_UPDATE=0; MODE=round
while [ $# -gt 0 ]; do
  case "$1" in
    --name) NAME=${2:?--name needs a value}; shift 2 ;;
    --prefix) PREFIX=${2?--prefix needs a value}; shift 2 ;;
    --update-scripts) UPDATE=1; shift ;;
    --product) PRODUCT=${2:?--product needs the folder of the factory of a product}; PRODUCTS=$((PRODUCTS + 1)); shift 2 ;;
    --as-it-is) AS_IT_IS=1; shift ;;
    --with-open-rounds) WITH_OPEN=1; shift ;;
    --from) FROM=${2:?--from needs the factory folder of a round}; shift 2 ;;
    --take) TAKE+=("${2:?--take needs the path of a file in the folder of the round}"); shift 2 ;;
    --update) TAKE_UPDATE=1; shift ;;
    --new-product) MODE="new-product"; PRODUCT=${2:?--new-product needs a folder}; PRODUCTS=$((PRODUCTS + 1)); shift 2 ;;
    --update-product) MODE="update-product"; PRODUCT=${2:?--update-product needs the folder of the factory of a product}; PRODUCTS=$((PRODUCTS + 1)); shift 2 ;;
    -h|--help) usage; exit 0 ;;
    -*) echo "factory-init: unknown option $1" >&2; exit 2 ;;
    *)
      if [ -n "$DIR" ]; then echo "factory-init: give one directory" >&2; exit 2; fi
      DIR=$1; shift ;;
  esac
done

if [ "$PRODUCTS" -gt 1 ]; then
  echo "factory-init: give one of --product, --new-product and --update-product, with one folder" >&2; exit 2
fi
case "$NAME" in
  *$'\n'*|*$'\t'*) echo "factory-init: the name of a round is one line, without a tab" >&2; exit 2 ;;
esac
# A path that starts with a dash would be read as an option by the commands below.
case "$DIR" in -*) DIR="./$DIR" ;; esac
case "$PRODUCT" in -*) PRODUCT="./$PRODUCT" ;; esac
case "$FROM" in -*) FROM="./$FROM" ;; esac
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
if [ "$TAKE_UPDATE" = 1 ] && [ "$MODE" != take ]; then
  echo "factory-init: --update goes with --take, --from and --product" >&2; exit 2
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
  if [ "$TAKE_UPDATE" = 1 ]; then args+=(--update); fi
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
  product_pages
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
  if [ -L "$PRODUCT/factory" ] || [ -n "$(find "$PRODUCT/factory" -type l 2> /dev/null | head -n 1)" ]; then
    die "$PRODUCT/factory is a link, or has a link in it: the files of a product are files, so that what is checked is what a round gets"
  fi
fi

# --- The factory of a product: a file of a round ---------------------------------------------

if [ "$MODE" = take ]; then
  report=$(adopt) || exit 1
  note_bases
  echo "factory-init: $PRODUCT"
  printf '%s\n' "$report"
  echo "Read what was taken, and commit it with the operator's OK."
  exit 0
fi

# --- The factory of a product: what the skill changed since ----------------------------------

if [ "$MODE" = update-product ]; then
  if [ -n "$DIR" ]; then echo "factory-init: --update-product takes the folder of the product, and no other" >&2; exit 2; fi
  if ! command -v git > /dev/null 2>&1; then die "no git in PATH: the merge is git's"; fi
  if ! git -C "$PRODUCT" rev-parse --git-dir > /dev/null 2>&1; then
    die "$PRODUCT is not in a git repository. The update changes its files in place: git is what shows the change, and takes it back. Run git init there and commit, then run this again"
  fi
  if [ -n "$(git -C "$PRODUCT" status --porcelain -- factory .skeleton 2> /dev/null)" ]; then
    die "factory/ or .skeleton/ of $PRODUCT has changes that are not committed: commit them or take them back first, so that the update is one change to read"
  fi
  merged=""; conflicts=""; recorded=""; pending=""; older=""; current=0
  while IFS= read -r -d '' own; do
    rel=${own#"$PRODUCT/factory/"}
    src="$TEMPLATES/$rel"; base="$PRODUCT/.skeleton/$rel"
    if [ ! -f "$src" ]; then continue; fi  # a file of the product's own: the skill has none to merge
    # A conflict of an earlier update that nobody decided: nothing is merged on top of it.
    if marked "$own"; then pending="$pending factory/$rel"; continue; fi
    if [ ! -f "$base" ]; then
      # Seen for the first time: the product's file is taken as made from the template of now.
      mkdir -p "$(dirname "$base")"; cp "$src" "$base"; note_seen "$rel" "$src"; recorded="$recorded factory/$rel"; continue
    fi
    note_seen "$rel" "$base"
    if cmp -s "$base" "$src"; then current=$((current + 1)); continue; fi
    # A template that the product has had already, and is not its last: the skill that runs is the older one.
    if seen "$rel" "$src"; then older="$older factory/$rel"; continue; fi
    count=0
    git merge-file -L "this product" -L "the skill, when the product took it" -L "the skill, now" \
      "$own" "$base" "$src" > /dev/null 2>&1 || count=$?
    if [ "$count" -ge 128 ]; then die "factory/$rel could not be merged: git merge-file failed"; fi
    cp "$src" "$base"; note_seen "$rel" "$src"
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
  if [ -n "$older" ]; then
    echo "  OLDER SKILL for:$older. The product was brought up to a newer template than the one of the skill that runs: nothing was merged into these files. Install the newer skill"
  fi
  if [ -n "$conflicts$pending$older" ]; then exit 1; fi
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
  stale=""; older=""; unresolved=""; shadows=""
  # The names of the skill's scripts, in small letters: some disks do not tell Bin/ from bin/.
  # bin/factory is the skill's too, also where it is built and not among the scripts.
  scripts_there=" factory $(for script in "$SKILL"/scripts/*; do basename "$script"; done | tr '[:upper:]' '[:lower:]' | tr '\n' ' ')"
  while IFS= read -r -d '' own; do
    rel=${own#"$PRODUCT/factory/"}
    lower=$(printf '%s' "$rel" | tr '[:upper:]' '[:lower:]')
    case "$lower" in
      bin/*)
        first=${lower#bin/}; first=${first%%/*}
        case "$scripts_there" in *" $first "*) shadows="$shadows factory/$rel" ;; esac
        ;;
    esac
    src="$TEMPLATES/$rel"; base="$PRODUCT/.skeleton/$rel"
    # Only a file that has a template is merged, so only such a file can have the markers of a merge.
    if [ -f "$src" ] && marked "$own"; then unresolved="$unresolved factory/$rel"; fi
    if [ -f "$src" ] && [ -f "$base" ] && ! cmp -s "$base" "$src"; then
      if seen "$rel" "$src"; then older="$older factory/$rel"; else stale="$stale factory/$rel"; fi
    fi
  done < <(find "$PRODUCT/factory" -type f -print0)
  if [ -n "$shadows" ]; then
    die "the product has$shadows: a script of the skill is not replaced by a product. Give it a name of its own, or propose the change to the skill"
  fi
  if [ -n "$unresolved" ]; then
    die "these files of the product still have the markers of a conflict:$unresolved. Decide, remove the markers and commit, then start the round"
  fi
  if [ -n "$older" ] && [ "$AS_IT_IS" = 0 ]; then
    die "the skill that runs is older than this product, which was brought up to a newer template for:$older. Install the newer skill, or start this round with --as-it-is"
  fi
  if [ -n "$stale" ] && [ "$AS_IT_IS" = 0 ]; then
    die "the skill changed these templates since the product took them:$stale. Run $0 --update-product $PRODUCT and read what it brings in, or start this round with --as-it-is"
  fi
  # A folder that bin/factory close closed is the record of that round: its board, its plan and
  # its numbers. One product ran four rounds in one folder, and they could not be told apart.
  if [ -e "$DIR/state/closed" ]; then
    die "$DIR is the folder of a round that was closed ($(sed -n 's/^closed: //p' "$DIR/state/closed" | head -n 1)): a new round takes a folder of its own. To go on with that round instead, remove $DIR/state/closed and run this again"
  fi
  # A round of this product that was started on this machine and never closed.
  open=""; gone=""
  if [ -f "$PRODUCT/.open-rounds" ] && [ "$WITH_OPEN" = 0 ]; then
    here=""; if [ -d "$DIR" ]; then here=$(cd "$DIR" && pwd -P); fi
    while IFS=$'\t' read -r folder round _; do
      if [ -z "$folder" ]; then continue; fi
      if [ ! -d "$folder" ]; then gone="$gone \"$round\" in $folder;"; continue; fi
      if [ -e "$folder/state/closed" ] || [ "$(cd "$folder" && pwd -P)" = "$here" ]; then continue; fi
      open="$open \"$round\" in $folder;"
    done < "$PRODUCT/.open-rounds"
  fi
  if [ -n "$gone" ]; then
    echo "factory-init: note: the product has these rounds as open, and their folders are not there:$gone a folder that was moved is still a round to close" >&2
  fi
  if [ -n "$open" ]; then
    die "a round of this product is not closed:$open run its bin/factory close, which keeps what stays of it, or start this one with --with-open-rounds"
  fi
fi

# A skill that has the source of the factory command: it is built now, before anything is
# made, so that a build that fails leaves nothing behind. A scripts/factory next to the source
# is a build of some earlier day, and is not taken.
built=""
if [ -d "$SKILL/cmd/factory" ] && { [ "$UPDATE" = 1 ] || [ ! -e "$DIR/bin/factory" ]; }; then
  if ! command -v go > /dev/null 2>&1; then
    die "no go in PATH: $SKILL has the source of the factory command, and go builds it. Install Go, or install the skill with its install.sh on a machine that has it"
  fi
  built=$(mktemp -d "${TMPDIR:-/tmp}/factory-build.XXXXXX")
  trap 'rm -rf "$built"' EXIT
  # The same settings as in install.sh: none of the caller's reaches the build.
  (cd "$SKILL" && GOFLAGS=-mod=readonly GOWORK=off CGO_ENABLED=0 \
    GOOS="$(go env GOHOSTOS)" GOARCH="$(go env GOHOSTARCH)" \
    go build -trimpath -buildvcs=false -o "$built/factory" ./cmd/factory) \
    || die "go could not build the factory command from $SKILL: nothing was made"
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
# What stays of a round is kept in the product under its name: bin/factory close makes the same
# name of a folder out of it. The product is shared, so the name may be somebody else's.
if [ -n "$PRODUCT" ] && [ ! -e "$DIR/state/origin" ]; then
  slug=$(printf '%s' "$NAME" | tr '[:upper:]' '[:lower:]' | LC_ALL=C sed -E 's/[^a-z0-9._-]+/-/g; s/^-+//; s/-+$//')
  if ! printf '%s' "$slug" | LC_ALL=C grep -q '^[a-z0-9]'; then slug=""; fi
  why=""
  if [ -z "$slug" ]; then
    why="the name of the round, \"$NAME\", has no letter from a to z or digit to start the name of a folder with: what stays of the round is kept in the product under its name"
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
esc() { printf '%s' "$1" | LC_ALL=C sed 's/[&|\\]/\\&/g'; }
dir_e=$(esc "$DIR"); name_e=$(esc "$NAME")
# put <source> <destination>: the file with the three placeholders filled. What is not text
# is copied as it is, and a file that can be run stays one.
put() {
  local new="$2.new.$$"
  # In the C locale sed takes a byte that is not UTF-8 as it is: the placeholders are ASCII.
  if [ ! -s "$1" ] || LC_ALL=C grep -I -q . "$1" 2> /dev/null; then
    LC_ALL=C sed -e "s|{{FACTORY}}|$dir_e|g" -e "s|{{NAME}}|$name_e|g" -e "s|{{PREFIX}}|$PREFIX|g" "$1" > "$new" \
      || { rm -f "$new"; die "$2 could not be written from $1: nothing of it was left, and this can be run again"; }
  else
    cp "$1" "$new" || { rm -f "$new"; die "$2 could not be copied from $1: nothing of it was left, and this can be run again"; }
  fi
  if [ -x "$1" ]; then chmod +x "$new"; fi
  mv "$new" "$2"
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
    top=$(git -C "$PRODUCT" rev-parse --show-toplevel 2> /dev/null || true)
    if [ -z "$top" ]; then
      commit="not a repository"
    else
      commit=$(git -C "$PRODUCT" rev-parse --short HEAD 2> /dev/null || echo "no commit yet")
      if [ "$(cd "$top" && pwd -P)" != "$(cd "$PRODUCT" && pwd -P)" ]; then commit="$commit of $top, the repository that it is in"; fi
      if [ -n "$(git -C "$PRODUCT" status --porcelain -- . 2> /dev/null)" ]; then commit="$commit, with changes that are not committed"; fi
    fi
    printf '%s\n' "skill: ${version:-unknown}" "product: $PRODUCT" "product-commit: $commit" \
      "made: $(date '+%Y-%m-%d %H:%M')" > "$DIR/state/origin"
  fi
  # The product remembers, on this machine, that this round is open: bin/factory close takes the line out.
  # A name given to awk with -v would lose its backslashes.
  here=$(cd "$DIR" && pwd -P)
  if ! HERE="$here" awk -F'\t' '$1 == ENVIRON["HERE"] { found = 1 } END { exit found ? 0 : 1 }' "$PRODUCT/.open-rounds" 2> /dev/null; then
    printf '%s\t%s\t%s\n' "$here" "$NAME" "$(date '+%Y-%m-%d %H:%M')" >> "$PRODUCT/.open-rounds"
  fi
fi

scripts=0
# to_bin <file>: into bin/, as a new file that takes the place of the old one. A command that
# is running, such as bin/factory wait, keeps the file it started from: writing into it fails
# on Linux, and macOS kills a program whose file changed.
to_bin() {
  local dst new
  dst="$DIR/bin/$(basename "$1")"
  if [ -e "$dst" ] && [ "$UPDATE" = 0 ]; then return 0; fi
  new="$dst.new.$$"
  { cp "$1" "$new" && chmod +x "$new" && mv "$new" "$dst"; } \
    || { rm -f "$new"; die "$dst could not be copied from $1: this can be run again"; }
  scripts=$((scripts + 1))
}
for src in "$SKILL"/scripts/*; do
  # A folder there is not a script: Python leaves one, __pycache__, when a script is imported.
  if [ ! -f "$src" ]; then continue; fi
  base=$(basename "$src")
  # factory-init.sh and factory-adopt.py make factories: they are not the scripts of a round.
  case "$base" in factory-*) continue ;; esac
  if [ "$base" = factory ] && [ -d "$SKILL/cmd/factory" ]; then continue; fi  # built from the source
  to_bin "$src"
done
if [ -n "$built" ]; then to_bin "$built/factory"; fi

echo "factory-init: $DIR"
if inside=$(git -C "$DIR" rev-parse --show-toplevel 2> /dev/null) && [ -n "$inside" ]; then
  echo "  note: this folder is inside the repository $inside: a factory folder works outside every repository"
fi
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
