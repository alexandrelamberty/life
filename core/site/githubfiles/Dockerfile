# Written by life site github: one built site (public/, or public/<section>)
# served by nginx on port 80. The workflow gives the site as the build context
# "site". By hand:
#   docker build --build-context site=public -t mysite deploy
FROM nginx:stable-alpine-slim
COPY nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=site / /usr/share/nginx/html/
EXPOSE 80
