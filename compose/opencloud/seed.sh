#!/bin/sh
# the demo's people, groups, spaces and files, made once by admin beside the running server, with
# what alice does herself made as alice; the opencloud CLI only reaches the services from inside
# this container. CI runs it from outside with SEED_CLOUD and admin's password in
# SEED_ADMIN_PASSWORD, by basic auth, where ci.sh gave every other user the password demo. The files
# are the tree next to this script, a folder per space; a space that is there already is left as it
# is.
set -eu

cloud=${SEED_CLOUD:-http://localhost:9200}
seed=$(dirname "$0")/seed
manager=312c0871-5ef7-4b3a-85b6-0e4074c64049
space_editor=58c63c02-1d89-4572-916a-870abc5a1b7d
space_viewer=a8d5fe5e-96e3-418d-825b-534dbdf22b99
viewer=b1e2218d-eef8-4d4c-b82d-0f1a1b48f3b5
editor=fb6c3e19-e378-47e5-b277-9732f9de6e21
# the role Space Admin is the same on every instance, its application is made by opencloud init
space_admin=2aadd357-682c-406b-8874-293091995fdd

# the first "name":"value" of the answer
field() { grep -o "\"$1\":\"[^\"]*\"" | head -n 1 | cut -d '"' -f 4; }

until curl -fs -o /dev/null "$cloud/status.php"; do sleep 2; done

# a token of the user for ten minutes, or the password CI signs in with
token_of() {
  if [ -n "${SEED_ADMIN_PASSWORD:-}" ]; then
    if [ "$1" = admin ]; then echo "$SEED_ADMIN_PASSWORD"; else echo demo; fi
    return
  fi

  t=''
  until [ -n "$t" ]; do
    t=$(opencloud auth-app create --user-name "$1" --expiration 10m 2>/dev/null | sed -n 's/^ *token: //p') || true
    [ -n "$t" ] || sleep 2
  done
  echo "$t"
}

login() { token=$(token_of admin); }

api() { curl -fsS -u "admin:$token" "$@"; }
json() { api -H 'Content-Type: application/json' "$@"; }

# the users exist once they signed in, which the app-tokens service does, however long it takes
id_of() {
  until id=$(api "$cloud/graph/v1.0/users?\$search=$1" 2>/dev/null | field id) && [ -n "$id" ]; do
    [ "$(curl -s -o /dev/null -w '%{http_code}' -u "admin:$token" "$cloud/graph/v1.0/me")" = 401 ] && login
    sleep 2
  done
  echo "$id"
}

login
alice=$(id_of alice)
bob=$(id_of bob)
carol=$(id_of carol)
dave=$(id_of dave)

# the wait may have used up the first token
login
application=$(api "$cloud/graph/v1.0/applications" | grep -o '"displayName":"OpenCloud","id":"[^"]*"' | cut -d '"' -f 8)

# a user has one role, the assignment replaces User
if ! api "$cloud/graph/v1.0/users/$alice/appRoleAssignments" | grep -q "$space_admin"; then
  json -o /dev/null "$cloud/graph/v1.0/users/$alice/appRoleAssignments" \
    --data "{\"principalId\":\"$alice\",\"appRoleId\":\"$space_admin\",\"resourceId\":\"$application\"}"
  echo "seed: alice is a space admin"
fi

# group name user...; the same as in Rauthy's bootstrap, OpenCloud sets a person's groups to the
# groups claim at every sign-in by OpenID Connect
group() {
  name=$1
  shift
  api "$cloud/graph/v1.0/groups?\$search=$name" | grep -q "\"displayName\":\"$name\"" && return
  id=$(json "$cloud/graph/v1.0/groups" --data "{\"displayName\":\"$name\"}" | field id)
  for user; do
    json -o /dev/null "$cloud/graph/v1.0/groups/$id/members/\$ref" --data "{\"@odata.id\":\"$cloud/graph/v1.0/users/$user\"}"
  done
  echo "seed: the group $name is made"
}

group Support "$bob"
group Engineering "$alice" "$carol"
engineering=$(api "$cloud/graph/v1.0/groups?\$search=Engineering" | field id)

# the file id of path in the drive, as the user of the curl function given
fileid() {
  "$1" -X PROPFIND -H 'Depth: 0' "$cloud/dav/spaces/$2/$3" \
    --data '<d:propfind xmlns:d="DAV:" xmlns:oc="http://owncloud.org/ns"><d:prop><oc:fileid/></d:prop></d:propfind>' |
    sed -n 's/.*<oc:fileid>\([^<]*\)<.*/\1/p'
}

# the tree dir into the drive, as the user of the curl function given
upload() {
  (cd "$3" && find . -mindepth 1 -type d | sort) | while read -r d; do
    "$1" -o /dev/null -X MKCOL "$cloud/dav/spaces/$2/${d#./}"
  done
  # a PUT from stdin goes chunked, which OpenCloud refuses; --data-binary sends its length
  (cd "$3" && find . -type f | sort) | while read -r f; do
    "$1" -o /dev/null -X PUT --data-binary "@$3/${f#./}" "$cloud/dav/spaces/$2/${f#./}"
  done
}

# invite drive item recipient type role: item is root for the space itself
invite() {
  at=root
  [ "$2" = root ] || at="items/$2"
  json -o /dev/null "$cloud/graph/v1beta1/drives/$1/$at/invite" \
    --data "{\"recipients\":[{\"objectId\":\"$3\",\"@libre.graph.recipient.type\":\"$4\"}],\"roles\":[\"$5\"]}"
}

# tag drive path tag...: OpenCloud keeps an item's tags as one text, so a tag holds no comma
tag() {
  drive=$1 path=$2
  shift 2
  tags=$(printf '"%s",' "$@")
  json -o /dev/null -X PUT "$cloud/graph/v1.0/extensions/org.libregraph/tags" \
    --data "{\"resourceId\":\"$(fileid api "$drive" "$path")\",\"tags\":[${tags%,}]}"
}

# space name dir description: the project space made, with the files of dir and its readme and
# image from .space, the folder OpenCloud's web UI keeps them in; its id in drive
space() {
  drive=''
  if api "$cloud/graph/v1.0/drives" | grep -q "\"name\":\"$1\""; then
    echo "seed: the space $1 is there already"
    return 1
  fi
  drive=$(json "$cloud/graph/v1.0/drives" --data "{\"name\":\"$1\",\"driveType\":\"project\",\"description\":\"$3\"}" | field id)
  upload api "$drive" "$seed/$2"
  json -o /dev/null -X PATCH "$cloud/graph/v1.0/drives/$drive" --data "{\"special\":[
    {\"specialFolder\":{\"name\":\"readme\"},\"id\":\"$(fileid api "$drive" .space/readme.md)\"},
    {\"specialFolder\":{\"name\":\"image\"},\"id\":\"$(fileid api "$drive" .space/image.png)\"}]}"
  echo "seed: the space $1 is made"
}

handbook=''
if space Handbook handbook "How we work"; then
  handbook=$drive
  invite "$drive" root "$alice" user "$manager"
  invite "$drive" root "$bob" user "$space_viewer"
  tag "$drive" policies/security.md policy security
  tag "$drive" policies/holidays.md policy
fi

if space Engineering engineering "Decisions, runbooks and releases"; then
  invite "$drive" root "$carol" user "$manager"
  invite "$drive" root "$engineering" group "$space_editor"
  invite "$drive" root "$bob" user "$space_viewer"
  # each PUT over a file keeps the one before as a version: the checklist ticks an item a time
  for n in 1 2 3 4; do
    awk -v n="$n" '/- \[ \]/ && t < n { sub(/\[ \]/, "[x]"); t++ } 1' "$seed/engineering/releases/checklist.md" |
      api -o /dev/null -X PUT --data-binary @- "$cloud/dav/spaces/$drive/releases/checklist.md"
  done
  tag "$drive" adr/0001-record-decisions.md adr accepted
  tag "$drive" adr/0002-use-postgres.md adr accepted
  tag "$drive" adr/0003-event-bus.md adr proposed
fi

if space Marketing marketing "Campaigns and brand"; then
  invite "$drive" root "$bob" user "$manager"
  invite "$drive" root "$alice" user "$space_editor"
  tag "$drive" campaigns/spring-2026 campaign spring-2026
  tag "$drive" assets/hero-spring.png campaign final
  tag "$drive" assets/logo-draft.png draft
  # OpenCloud asks a password of every public link
  json -o /dev/null "$cloud/graph/v1beta1/drives/$drive/items/$(fileid api "$drive" assets)/createLink" \
    --data '{"type":"view","displayName":"Agencies","password":"Demo-Pass-2026!"}'
fi

if space Finance finance "Invoices and budgets"; then
  invite "$drive" root "$dave" user "$manager"
  invite "$drive" root "$alice" user "$space_viewer"
  for f in 2026-01-hosting 2026-02-hosting 2026-03-hosting; do
    tag "$drive" "invoices/2026/$f.txt" invoice hosting
  done
  tag "$drive" invoices/2026/2026-02-receipt-train.txt receipt travel
  # a quota the files fill to 92%, past the nine tenths that warn of a full space
  used=$(find "$seed/finance" -type f -exec cat {} + | wc -c)
  json -o /dev/null -X PATCH "$cloud/graph/v1.0/drives/$drive" --data "{\"quota\":{\"total\":$((used * 100 / 92))}}"
fi

if space "Archive 2025" archive-2025 "Last year's reports"; then
  invite "$drive" root "$alice" user "$manager"
  # disabled, its members see it no more until a space admin restores it
  api -o /dev/null -X DELETE "$cloud/graph/v1.0/drives/$drive"
fi

# bob's own: a handover he shares with alice, which she finds among what others share with her
# and in her notifications
bob_token=$(token_of bob)
as_bob() { curl -fsS -u "bob:$bob_token" "$@"; }
bob_personal=$(as_bob "$cloud/graph/v1.0/me/drive" | field id)
if [ -z "$(fileid as_bob "$bob_personal" support-handover.md 2>/dev/null)" ]; then
  upload as_bob "$bob_personal" "$seed/bob"
  as_bob -o /dev/null -H 'Content-Type: application/json' \
    "$cloud/graph/v1beta1/drives/$bob_personal/items/$(fileid as_bob "$bob_personal" support-handover.md)/invite" \
    --data "{\"recipients\":[{\"objectId\":\"$alice\",\"@libre.graph.recipient.type\":\"user\"}],\"roles\":[\"$viewer\"]}"
  echo "seed: bob's files are made"
fi

# alice's own: her files, a folder bob may edit, one in her trash, and favorites
alice_token=$(token_of alice)
as_alice() { curl -fsS -u "alice:$alice_token" "$@"; }
personal=$(as_alice "$cloud/graph/v1.0/me/drive" | field id)
if [ -n "$(fileid as_alice "$personal" notes 2>/dev/null)" ]; then
  echo "seed: alice's files are there already"
  exit 0
fi

upload as_alice "$personal" "$seed/alice"
as_alice -o /dev/null -X DELETE "$cloud/dav/spaces/$personal/old-draft.md"
as_alice -o /dev/null -H 'Content-Type: application/json' \
  "$cloud/graph/v1beta1/drives/$personal/items/$(fileid as_alice "$personal" trip-lisbon)/invite" \
  --data "{\"recipients\":[{\"objectId\":\"$bob\",\"@libre.graph.recipient.type\":\"user\"}],\"roles\":[\"$editor\"]}"
follow() { as_alice -o /dev/null -X POST "$cloud/graph/v1.0/me/drive/items/$(fileid as_alice "$1" "$2")/follow"; }
follow "$personal" todo.md
[ -z "$handbook" ] || follow "$handbook" guides/onboarding.md
echo "seed: alice's files are made"
