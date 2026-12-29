# Written by life site github: one built site (public/, or public/<section>)
# served by nginx on port 8080, as a user without rights. The workflow gives
# the site as the build context "site". By hand:
#   docker build --build-context site=public -t mysite deploy
FROM nginxinc/nginx-unprivileged:stable-alpine
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=site / /usr/share/nginx/html/
