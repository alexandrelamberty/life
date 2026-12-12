#!/bin/sh
# Adds a copy of every release file with the version in its name, beside the
# unversioned one (decision 0050): releases/latest/download/<name> keeps
# working, and a downloaded file still says which release it is from.
#
#   versioned.sh <dir> <version>   e.g. versioned.sh release 0.1.0
#
# life_linux_amd64.tar.gz → life_0.1.0_linux_amd64.tar.gz,
# life-android.apk → life-android_0.1.0.apk. The install scripts and
# SHA256SUMS are left alone.
set -eu
dir=${1:?usage: versioned.sh <dir> <version>}
ver=${2:?usage: versioned.sh <dir> <version>}
for f in "$dir"/*; do
	[ -f "$f" ] || continue
	name=${f##*/}
	case $name in
	install.sh | install.ps1 | SHA256SUMS) continue ;;
	*_*) new="${name%%_*}_${ver}_${name#*_}" ;; # product_os_arch…
	*.*) new="${name%%.*}_${ver}.${name#*.}" ;; # product.ext
	*) new="${name}_${ver}" ;;
	esac
	cp -- "$f" "$dir/$new"
done
