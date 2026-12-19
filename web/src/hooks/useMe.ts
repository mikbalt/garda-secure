import { useQuery } from '@tanstack/react-query'
import { me } from '../api/resources/org'

/**
 * The signed-in principal as the API sees it (`GET /me`): Keycloak subject
 * (= user id in `/users`), roles and the site scoping (D-042).
 */
export const useMe = () => useQuery(me.get())
