#!/bin/sh
cd "$(dirname "$0")"
for s in 01_detection.sh 02_cost.sh 03_heap.sh 04_session.sh; do
  sh "$s"
  echo
done
echo "all labs done — see labs/results/"
