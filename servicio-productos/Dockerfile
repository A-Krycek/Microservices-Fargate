FROM node:22-alpine
WORKDIR /srv
COPY package.json .
RUN npm install --omit=dev --no-audit --no-fund
COPY index.js .
ENV SQLITE_FILE=/datos/products.db
EXPOSE 8003
CMD ["node", "index.js"]
