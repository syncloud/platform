#!/bin/bash -eE
set -o pipefail

DIR=$( cd "$( dirname "${BASH_SOURCE[0]}" )" && cd .. && pwd )
BTRFS=${DIR}/btrfs/bin/btrfs.sh
MKFS=${DIR}/btrfs/bin/mkfs.sh
DATA=/opt/disk/external
WORK=/mnt/storage-rebuild
LOG=/root/storage-rebuild.log
UNIT=storage-rebuild

usage() {
    echo "usage: $0 --keep <disk> --wipe <disk> [--exclude <folder in /data>]..."
    echo "<disk> is a device such as /dev/sda or a disk serial number"
    echo "copies the data of a two disk mirror from the kept disk onto a fresh filesystem on the wiped disk,"
    echo "leaving the excluded folders behind, then adds the kept disk back as the mirror"
    exit 1
}

ARGS=("$@")
KEEP=""
WIPE=""
EXCLUDE=()
while [[ $# -gt 0 ]]; do
    case "$1" in
        --keep) [[ $# -ge 2 ]] || usage; KEEP=$2; shift 2 ;;
        --wipe) [[ $# -ge 2 ]] || usage; WIPE=$2; shift 2 ;;
        --exclude) [[ $# -ge 2 ]] || usage; EXCLUDE+=("$2"); shift 2 ;;
        *) usage ;;
    esac
done
[[ -n "$KEEP" && -n "$WIPE" ]] || usage

if [[ -z "${STORAGE_REBUILD_UNIT:-}" ]]; then
    if [[ $EUID -ne 0 ]]; then
        echo "run it as root"
        exit 1
    fi
    if systemctl is-active --quiet $UNIT; then
        echo "a storage rebuild is already running, follow it with: tail -f $LOG"
        exit 1
    fi
    START=$(stat -c %s $LOG 2>/dev/null || echo 0)
    systemd-run --quiet --unit=$UNIT --collect --setenv=STORAGE_REBUILD_UNIT=1 \
        --property=StandardOutput=append:$LOG --property=StandardError=append:$LOG \
        "$DIR/bin/storage-rebuild-from-disk.sh" "${ARGS[@]}"
    echo "running in the background as $UNIT, closing this session does not stop it"
    echo "the log is $LOG, follow it again with: tail -f $LOG"
    PID=$(systemctl show -p MainPID --value $UNIT)
    if [[ "$PID" -gt 0 ]]; then
        tail -c +$(( START + 1 )) -f --pid=$PID $LOG
    else
        tail -c +$(( START + 1 )) $LOG
    fi
    grep -q "^storage rebuild finished" < <(tail -c +$(( START + 1 )) $LOG)
    exit 0
fi

STAGE=checks
APPS=""
MOUNT_UNIT=$(systemd-escape -p --suffix=mount $DATA)

fail() {
    echo "error: $*" >&2
    exit 1
}

finish() {
    local code=$?
    set +e
    if [[ $code -eq 0 ]]; then
        return
    fi
    umount $WORK/old $WORK/new 2>/dev/null
    case $STAGE in
        checks)
            echo "nothing was changed"
            ;;
        stopped)
            $BTRFS device scan $WIPE_DEV
            systemctl start $MOUNT_UNIT
            [[ -z "$APPS" ]] || snap start $APPS
            snap refresh --unhold $APPS platform
            echo "nothing was changed, the data disk is mounted again and the apps are started"
            ;;
        wiped)
            echo "$KEEP_DEV still holds all your data and was only read, $WIPE_DEV was wiped"
            echo "the apps are stopped and the data disk is not mounted, do not reboot and post this log"
            ;;
        copied)
            echo "your data is copied to $WIPE_DEV and verified, $KEEP_DEV was only read"
            echo "activating $WIPE_DEV failed, post this log"
            ;;
        adding)
            echo "your data is on $WIPE_DEV and in use, adding $KEEP_DEV back as the mirror failed, post this log"
            ;;
    esac
    echo "storage rebuild failed with exit code $code"
}
trap finish EXIT

disk() {
    local arg=$1
    local found=""
    local link target
    if [[ "$arg" == /dev/* ]]; then
        found=$(readlink -f "$arg")
    else
        for link in /dev/disk/by-id/*"$arg"; do
            [[ -e "$link" ]] || continue
            target=$(readlink -f "$link")
            if [[ -n "$found" && "$found" != "$target" ]]; then
                fail "more than one disk matches $arg"
            fi
            found=$target
        done
    fi
    [[ -b "$found" ]] || fail "no disk found for $arg"
    echo "$found"
}

raid1() {
    local df=$1
    local type profiles
    for type in Data Metadata; do
        profiles=$(echo "$df" | grep "^$type," | cut -d, -f2 | cut -d: -f1 | sort -u | tr -d ' ')
        [[ "$profiles" == "RAID1" ]] || return 1
    done
}

echo "storage rebuild started $(date -u)"
KEEP_DEV=$(disk "$KEEP")
WIPE_DEV=$(disk "$WIPE")
echo "keep $KEEP_DEV, wipe $WIPE_DEV, leave out: ${EXCLUDE[*]:-nothing}"
[[ "$KEEP_DEV" != "$WIPE_DEV" ]] || fail "the disk to keep and the disk to wipe are the same"
[[ "$(findmnt -n -o FSTYPE $DATA)" == "btrfs" ]] || fail "$DATA is not an active btrfs array"
SHOW=$($BTRFS filesystem show $DATA)
echo "$SHOW"
[[ $(echo "$SHOW" | grep -c "devid") -eq 2 ]] || fail "the array must have exactly two disks"
grep -q "path ${KEEP_DEV}\$" <<< "$SHOW" || fail "$KEEP_DEV is not in the array"
grep -q "path ${WIPE_DEV}\$" <<< "$SHOW" || fail "$WIPE_DEV is not in the array"
DF=$($BTRFS filesystem df $DATA)
echo "$DF"
raid1 "$DF" || fail "data and metadata must be RAID1, so that $KEEP_DEV holds a full copy"
USED=$(df -B1 --output=used $DATA | tail -1)
SIZE=$(blockdev --getsize64 $WIPE_DEV)
[[ $SIZE -gt $(( USED + USED / 10 )) ]] || fail "$WIPE_DEV is too small for the $USED bytes in use"
for name in "${EXCLUDE[@]}"; do
    [[ "$name" != */* ]] || fail "--exclude takes a folder name in $DATA, not a path: $name"
    [[ -e "$DATA/$name" ]] || fail "$DATA/$name does not exist"
done
if grep -qE '^(Do|Doing|Undo|Undoing)$' < <(snap changes 2>/dev/null | awk 'NR>1 {print $2}'); then
    fail "snap changes are in progress, try again when they are done"
fi
APPS=$(snap list | awk 'NR>1 && $1!="platform" {print $1}' | tr '\n' ' ')

STAGE=stopped
echo "== holding refreshes and stopping apps: ${APPS:-none}"
snap refresh --hold=48h $APPS platform || echo "warning: could not hold refreshes"
[[ -z "$APPS" ]] || snap stop $APPS
systemctl stop $MOUNT_UNIT
$BTRFS device scan --forget $WIPE_DEV
echo "== checking that $KEEP_DEV works on its own"
mkdir -p $WORK/old $WORK/new
mount -o degraded,ro $KEEP_DEV $WORK/old
ls $WORK/old
umount $WORK/old

STAGE=wiped
echo "== wiping $WIPE_DEV"
$MKFS -f -K -O ^block-group-tree -m single -d single $WIPE_DEV
udevadm settle
echo "== copying, $USED bytes"
mount -o degraded,ro $KEEP_DEV $WORK/old
mount $WIPE_DEV $WORK/new
SKIP=()
PRUNE=()
for name in "${EXCLUDE[@]}"; do
    SKIP+=(! -name "$name")
    PRUNE+=(-path "./$name" -prune -o)
done
find $WORK/old -mindepth 1 -maxdepth 1 "${SKIP[@]}" -exec cp -a -t $WORK/new {} +
echo "== comparing"
(cd $WORK/old && find . "${PRUNE[@]}" ! -path . -printf '%p %s %m %U\n' | sort) > $WORK/old.txt
(cd $WORK/new && find . ! -path . -printf '%p %s %m %U\n' | sort) > $WORK/new.txt
diff $WORK/old.txt $WORK/new.txt
echo "$(wc -l < $WORK/new.txt) files and folders match"
umount $WORK/old $WORK/new

STAGE=copied
echo "== starting apps and activating $WIPE_DEV"
[[ -z "$APPS" ]] || snap start $APPS
udevadm trigger --action=change --settle --name-match=$WIPE_DEV
snap run platform.cli storage activate $WIPE_DEV

STAGE=adding
echo "== adding $KEEP_DEV and rebuilding the mirror, this takes a while"
snap run platform.cli storage activate $KEEP_DEV $WIPE_DEV
SHOW=$($BTRFS filesystem show $DATA)
DF=$($BTRFS filesystem df $DATA)
echo "$SHOW"
echo "$DF"
raid1 "$DF" || fail "the mirror is not RAID1 after the rebuild"
[[ $(echo "$SHOW" | grep -c "devid") -eq 2 ]] || fail "the array does not have two disks after the rebuild"
snap refresh --unhold $APPS platform || echo "warning: could not remove the refresh hold"
rm -f $WORK/old.txt $WORK/new.txt
rmdir $WORK/old $WORK/new $WORK
STAGE=finished
echo "storage rebuild finished $(date -u)"
