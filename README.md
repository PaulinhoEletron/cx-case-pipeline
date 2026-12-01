# cx-case-pipeline

[![CI](https://github.com/PaulinhoEletron/cx-case-pipeline/actions/workflows/ci.yml/badge.svg)](https://github.com/PaulinhoEletron/cx-case-pipeline/actions/workflows/ci.yml)

Receives customer support cases from a web form, a signed webhook or `cx-bus` events, classifies them with a small Amazon Bedrock model that can only use read-only tools, and lets deterministic business rules make the final decision, keeping the full decision history of every case. Written in Go on AWS serverless, designed to cost at most US$ 1 per month.

Status: under construction.
