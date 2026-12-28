# Deploy

1. Merge to main; the pipeline builds and tags the image.
2. Watch the staging rollout on the dashboard for ten minutes.
3. Promote to production with the release job.

## Rollback

Run the release job with the previous tag. The database migrations are backward compatible for one
release, so a rollback needs no migration.
