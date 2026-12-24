# Design

Why behaviordiff works the way it does. Added to as it changes.

## The rule

A behavior is reported only if every run of the new side did it and no run of the old side did. Tests
are noisy; requiring both keeps noise out of the report. The cost: something that does not happen in
every run, or looks different in every run, is missed unless it is compared some other way.

## DNS names that change every run

Data can leave a machine inside the name being looked up, which then differs in every run. So names
are compared exactly, and in addition a domain that every new run looks something up under, and no old
run does, is reported as `*.domain`.

Rejected: replacing long labels with a placeholder. Short or chunked data slips under any length, and
a new host under a shared domain could look like one already seen.

Limit: if the old version already looked something up under that domain, changing names under it are
not reported.

## The old side's package.json

Both sides must run the same tests and settings, so the old side gets the new `package.json` with the
old dependencies. The file is edited in place, because a project's own tests may check how it is
formatted.
