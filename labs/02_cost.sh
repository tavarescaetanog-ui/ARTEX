#!/bin/sh
# Lab 02 — cost and utility
cd "$(dirname "$0")/.."
echo "=== LAB 02 cost ===" | tee labs/results/02.txt
go test -count=1 -v -run 'TestPathUtility|TestApplyMitigationLabel' ./agent/ 2>&1 | tee -a labs/results/02.txt
