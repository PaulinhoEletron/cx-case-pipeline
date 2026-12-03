# Deploy

CI deploys `main` to AWS through GitHub OIDC. No long-lived AWS keys exist.

## One-time setup (owner, from the laptop)

1. `aws sso login --profile paulo`
2. `make bootstrap-plan` shows the OIDC provider decision (`create_oidc_provider`)
   and the two IAM roles. Read it, then run `make bootstrap-apply`.
3. Copy the role ARNs from `terraform -chdir=infra/bootstrap output` and set:
   - `gh variable set AWS_DEPLOY_ROLE_ARN --body <deploy role arn>`
   - `gh variable set AWS_PLAN_ROLE_ARN --body <plan role arn>`
   - `gh variable set AWS_REGION --body us-east-1`
   - `gh secret set ALERT_EMAIL` (budget alert address)
4. GitHub, Settings, Environments: create `prod` with yourself as required reviewer.
5. `make webhook-secret` creates the SSM webhook secret if it is missing.

The bootstrap stack is never applied by CI: the deploy role cannot change itself,
the plan role, the OIDC provider or the bootstrap state.

## How deploys work

- Pull requests that touch `infra/` get a `terraform plan` comment (read-only
  plan role, `-lock=false`) plus the cost check. The job is skipped until
  `AWS_PLAN_ROLE_ARN` is set.
- A merge to `main` starts `deploy.yml`. It waits for approval of the `prod`
  environment, builds the Lambda zips, plans, runs `make cost-check` on the plan,
  applies that saved plan, then smoke-tests `/healthz` on the `live` alias.
- Runs are serialized (`deploy-prod`) and never cancelled midway.
- Locally, `make plan` is the same read-only plan with cost check.
