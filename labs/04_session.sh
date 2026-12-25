#!/bin/sh
# Lab 04 — session runner fallback
cd "$(dirname "$0")/.."
echo "=== LAB 04 session ===" | tee labs/results/04.txt
go test -count=1 -v -run 'TestStaticSkillRunner|TestLiveSkillRunner' ./agent/ 2>&1 | tee -a labs/results/04.txt
