# latestBuild folder cleanup

## Manual cleanup first

Answer these questions and manually cleanup before automatic cleanup can be
performed. It is just too many files otherwise and a lot of unnecessary work

- Why are all artifacts saved for every branch on G? Probably 1M files.
- ESBO and Translator builds on Tunnel branches?
- Why is Tunnel built both in Tunnel branches and in IDA_ICE branches?

## Pre cleanup Jenkins configuration

To avoid needing repeated cleanups

- Make ESBO builds only save latest build
- Fix retention rules for all builds in Jenkins


