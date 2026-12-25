#!/bin/sh
# Lab 01 — detection checks
cd "$(dirname "$0")/.."
echo "=== LAB 01 detection ===" | tee labs/results/01.txt
go test -count=1 -v -run 'TestLiveSkillRunner|TestClassifyMitigation' ./agent/ 2>&1 | tee -a labs/results/01.txt
