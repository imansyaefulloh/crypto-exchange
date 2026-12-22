#!/bin/sh
# Publishes one image and tries again when the registry refuses it.
# Our images share layers, and GitHub's registry sometimes answers "unknown blob"
# for a layer that another image has only just uploaded. A moment later it works.
set -eu
image=$1
pause=${PUSH_PAUSE:-5} # seconds, longer after every failure

for try in 1 2 3 4 5; do
	docker push -q "$image" && exit
	[ "$try" = 5 ] && break
	echo "push $try of $image failed, trying again" >&2
	sleep $((pause * try))
done
echo "gave up on $image" >&2
exit 1
