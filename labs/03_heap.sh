#!/bin/sh
# Lab 03 — real heap spray
cd "$(dirname "$0")/.."
echo "=== LAB 03 heap ===" | tee labs/results/03.txt
go test -count=1 -v -run TestHeapSequenceReal ./agent/skills_exec/ 2>&1 | tee -a labs/results/03.txt
